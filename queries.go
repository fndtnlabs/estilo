package estilo

import (
	"iter"
	"sort"
	"strings"
)

// Call is a function call that [Document.Calls] finds, such as v-bind(color) or url(a.png). Name
// spans the function name without the (, and Arguments the text inside the parentheses, without
// the quotes of a lone string argument.
type Call struct {
	Span

	Name      Span
	Arguments Span
}

type callFinder struct {
	document *Document
	tokens   []Token
	calls    []Call
	open     []openBlock
}

type openBlock struct {
	closer TokenKind
	call   int
	first  int
	count  int
}

// Text returns the raw text of span, which must lie within the source.
func (d *Document) Text(span Span) string {
	return d.Source[span.Start:span.End]
}

// Normalized returns the text of the tokens within span without comments, with whitespace
// collapsed and trimmed.
func (d *Document) Normalized(span Span) string {
	if span.Start >= span.End {
		return ""
	}

	tokens := d.Tokens[sort.Search(len(d.Tokens), func(index int) bool {
		return d.Tokens[index].End > span.Start
	}):]

	var text strings.Builder

	space := false

	for _, token := range tokens {
		if token.Start >= span.End {
			break
		}

		switch token.Kind {
		case CommentToken, LineCommentToken:
			continue
		case WhitespaceToken:
			space = text.Len() > 0

			continue
		case IdentToken, FunctionToken, AtKeywordToken, HashToken, StringToken, BadStringToken,
			URLToken, BadURLToken, DelimToken, NumberToken, PercentageToken, DimensionToken,
			CDOToken, CDCToken, ColonToken, SemicolonToken, CommaToken, OpenSquareToken,
			CloseSquareToken, OpenParenToken, CloseParenToken, OpenCurlyToken, CloseCurlyToken,
			InterpolationToken, VariableToken, endOfTokens:
		}

		if space {
			text.WriteByte(' ')

			space = false
		}

		text.WriteString(d.Source[max(token.Start, span.Start):min(token.End, span.End)])
	}

	return text.String()
}

// PreludeText returns the [Document.Normalized] text of node's Prelude, or the raw value of a
// custom property.
func (d *Document) PreludeText(node *Node) string {
	if node.Kind == DeclarationNode && d.isCustomProperty(node.Name) {
		return d.Text(d.customPropertyValue(node))
	}

	if len(node.Prelude) == 0 {
		return ""
	}

	return d.Normalized(
		Span{Start: node.Prelude[0].Start, End: node.Prelude[len(node.Prelude)-1].End},
	)
}

func (d *Document) isCustomProperty(name Span) bool {
	text := d.Text(name)
	if !d.rawCustomNames && strings.IndexByte(text, '\\') >= 0 {
		text = Unescape(text)
	}

	return strings.HasPrefix(text, "--")
}

func (d *Document) customPropertyValue(node *Node) Span {
	tokens := d.Tokens

	first := sort.Search(len(tokens), func(index int) bool {
		return tokens[index].Start >= node.Name.End
	})
	for first < len(tokens) && tokens[first].Kind != ColonToken {
		first++
	}

	first = min(first+1, len(tokens))
	valueEnd := node.Name.End

	if len(node.Prelude) > 0 {
		valueEnd = node.Prelude[len(node.Prelude)-1].End
	}

	end := first
	for end < len(tokens) && (isTrivia(tokens[end].Kind) || tokens[end].End <= valueEnd) {
		end++
	}

	value := trimWhitespace(tokens[first:end])
	if len(value) == 0 {
		return Span{Start: node.Name.End, End: node.Name.End}
	}

	return Span{Start: value[0].Start, End: value[len(value)-1].End}
}

func trimWhitespace(tokens []Token) []Token {
	for len(tokens) > 0 && tokens[0].Kind == WhitespaceToken {
		tokens = tokens[1:]
	}

	for len(tokens) > 0 && tokens[len(tokens)-1].Kind == WhitespaceToken {
		tokens = tokens[:len(tokens)-1]
	}

	return tokens
}

// Calls yields each function call in tokens, at any depth and in source order.
func (d *Document) Calls(tokens []Token) iter.Seq[Call] {
	return func(yield func(Call) bool) {
		for _, call := range d.findCalls(tokens) {
			if !yield(call) {
				return
			}
		}
	}
}

func (d *Document) findCalls(tokens []Token) []Call {
	finder := callFinder{document: d, tokens: tokens}

	for index, token := range tokens {
		if !isTrivia(token.Kind) {
			finder.consume(index)
		}
	}

	if len(tokens) == 0 {
		return finder.calls
	}

	end := tokens[len(tokens)-1].End
	for _, block := range finder.open {
		finder.close(block, Span{Start: end, End: end})
	}

	return finder.calls
}

func (f *callFinder) consume(index int) {
	token := f.tokens[index]

	innermost := len(f.open) - 1
	if innermost >= 0 && token.Kind == f.open[innermost].closer {
		f.close(f.open[innermost], token.Span)
		f.open = f.open[:innermost]

		return
	}

	if innermost >= 0 {
		f.open[innermost].hold(index)
	}

	switch {
	case token.Kind == FunctionToken:
		f.open = append(
			f.open,
			openBlock{closer: CloseParenToken, call: len(f.calls)},
		)
		f.calls = append(f.calls, Call{
			Span:      token.Span,
			Name:      Span{Start: token.Start, End: token.End - 1},
			Arguments: Span{Start: token.End, End: token.End},
		})
	case token.Kind == URLToken:
		f.calls = append(f.calls, f.document.urlCall(token))
	case isOpener(token.Kind):
		f.open = append(f.open, openBlock{closer: closerOf(token.Kind), call: -1})
	default:
	}
}

func (b *openBlock) hold(index int) {
	b.count++
	if b.count > 1 {
		return
	}

	b.first = index
}

func (f *callFinder) close(block openBlock, closer Span) {
	if block.call < 0 {
		return
	}

	call := &f.calls[block.call]
	call.End = closer.End
	call.Arguments.End = closer.Start

	if block.count != 1 || f.tokens[block.first].Kind != StringToken {
		return
	}

	argument := f.tokens[block.first].Span
	call.Arguments = Span{Start: argument.Start + 1, End: argument.End}

	text := f.document.Text(argument)
	if len(text) > 1 && text[len(text)-1] == text[0] && !isEscaped(text, len(text)-1) {
		call.Arguments.End--
	}
}

func (d *Document) urlCall(token Token) Call {
	text := d.Text(token.Span)
	name := Span{Start: token.Start, End: token.Start + strings.IndexByte(text, '(')}

	contents := Span{Start: name.End + 1, End: token.End}
	if strings.HasSuffix(text, ")") && !isEscaped(text, len(text)-1) {
		contents.End--
	}

	for contents.Start < contents.End && isWhitespaceByte(d.Source[contents.Start]) {
		contents.Start++
	}

	for contents.End > contents.Start && isWhitespaceByte(d.Source[contents.End-1]) &&
		!isEscaped(d.Source, contents.End-1) {
		contents.End--
	}

	return Call{Span: token.Span, Name: name, Arguments: contents}
}

func isEscaped(text string, index int) bool {
	backslashes := 0
	for index > backslashes && text[index-1-backslashes] == '\\' {
		backslashes++
	}

	return backslashes%2 == 1
}

// Classes yields the name of each class selector in the document's rules, skipping the arguments of
// the functional pseudo-classes named in skipped, such as global.
func (d *Document) Classes(skipped ...string) iter.Seq[Span] {
	return func(yield func(Span) bool) {
		for node := range d.All() {
			if node.Kind != RuleNode {
				continue
			}

			if !d.yieldClasses(node.Prelude, skipped, yield) {
				return
			}
		}
	}
}

func (d *Document) yieldClasses(prelude []Token, skipped []string, yield func(Span) bool) bool {
	for index := 0; index < len(prelude); index++ {
		if d.isSkipped(prelude, index, skipped) {
			index = blockEnd(prelude, index)

			continue
		}

		name, found := d.className(prelude, index)
		if !found {
			continue
		}

		index = name
		if !yield(prelude[index].Span) {
			return false
		}
	}

	return true
}

func (d *Document) className(prelude []Token, dot int) (int, bool) {
	if prelude[dot].Kind != DelimToken || d.Source[prelude[dot].Start] != '.' {
		return dot, false
	}

	name := dot + 1
	for name < len(prelude) && prelude[name].Kind == CommentToken {
		name++
	}

	return name, name < len(prelude) && prelude[name].Kind == IdentToken
}

func (d *Document) isSkipped(prelude []Token, index int, skipped []string) bool {
	if prelude[index].Kind != FunctionToken {
		return false
	}

	previous := index - 1
	for previous >= 0 && prelude[previous].Kind == CommentToken {
		previous--
	}

	if previous < 0 || prelude[previous].Kind != ColonToken {
		return false
	}

	return namesInclude(skipped, d.Source[prelude[index].Start:prelude[index].End-1])
}

func blockEnd(tokens []Token, opener int) int {
	closers := []TokenKind{closerOf(tokens[opener].Kind)}

	for index := opener + 1; index < len(tokens); index++ {
		switch kind := tokens[index].Kind; {
		case isOpener(kind):
			closers = append(closers, closerOf(kind))
		case kind == closers[len(closers)-1]:
			closers = closers[:len(closers)-1]
			if len(closers) == 0 {
				return index
			}
		default:
		}
	}

	return len(tokens)
}
