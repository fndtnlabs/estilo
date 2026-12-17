package estilo

import (
	"slices"
	"strings"
)

const maxNesting = 512

const (
	importantFlag     = "important"
	tokensPerNode     = 8
	tokensPerTopLevel = 32
	tokensPerSpan     = 16
	minimumChunk      = 16

	namespacedVariableTokens = 3
)

type builder struct {
	source          string
	tokens          []Token
	dialect         *Dialect
	errors          []Error
	openers         []int
	blockEnds       []int
	scratch         []Node
	nodeChunk       []Node
	spanChunk       []Span
	pos             int
	depth           int
	rawDeclarations []string
	tooDeep         bool
	properties      bool
}

func build(sheet *Sheet, dialect *Dialect, tooDeep bool) []Error {
	treeBuilder := builder{
		source:  sheet.Source,
		tokens:  sheet.Tokens,
		dialect: dialect,
		scratch: make([]Node, 0, max(len(sheet.Tokens)/tokensPerTopLevel, minimumChunk)),
		tooDeep: tooDeep,
	}

	treeBuilder.consumeTopLevel()

	if len(treeBuilder.scratch) > 0 {
		sheet.Nodes = slices.Clip(treeBuilder.scratch)
	}

	return treeBuilder.errors
}

func (b *builder) consumeTopLevel() {
	for b.pos < len(b.tokens) {
		switch kind := b.tokens[b.pos].Kind; kind {
		case WhitespaceToken, CDOToken, CDCToken:
			b.pos++
		case CommentToken, LineCommentToken:
			b.consumeComment()
		case AtKeywordToken:
			b.consumeAtRule()
		case IdentToken, FunctionToken, HashToken, StringToken, BadStringToken, URLToken,
			BadURLToken, DelimToken, NumberToken, PercentageToken, DimensionToken, ColonToken,
			SemicolonToken, CommaToken, OpenSquareToken, CloseSquareToken, OpenParenToken,
			CloseParenToken, OpenCurlyToken, CloseCurlyToken, InterpolationToken, VariableToken,
			endOfTokens:
			b.consumeTopLevelItem(kind)
		}
	}
}

func (b *builder) consumeTopLevelItem(kind TokenKind) {
	semicolons := b.dialect.TopLevelSemicolons

	switch {
	case kind == SemicolonToken && semicolons:
		b.pos++
	case b.startsAtRule(b.pos):
		b.consumeAtRule()
	case b.dialect.TopLevelDeclarations || b.startsVariable(b.pos):
		b.consumeDeclarationOrRule()
	default:
		b.consumeQualifiedRule(semicolons, ErrInvalidRule)
	}
}

func (b *builder) consumeBlockContents() {
	for b.pos < len(b.tokens) {
		switch b.tokens[b.pos].Kind {
		case WhitespaceToken, SemicolonToken:
			b.pos++
		case CommentToken, LineCommentToken:
			b.consumeComment()
		case CloseCurlyToken:
			return
		case AtKeywordToken:
			b.consumeAtRule()
		case IdentToken, FunctionToken, HashToken, StringToken, BadStringToken, URLToken,
			BadURLToken, DelimToken, NumberToken, PercentageToken, DimensionToken, CDOToken,
			CDCToken, ColonToken, CommaToken, OpenSquareToken, CloseSquareToken, OpenParenToken,
			CloseParenToken, OpenCurlyToken, InterpolationToken, VariableToken, endOfTokens:
			b.consumeStatement()
		}
	}
}

func (b *builder) consumeStatement() {
	switch {
	case b.startsAtRule(b.pos):
		b.consumeAtRule()
	case b.properties:
		b.consumeProperty()
	default:
		b.consumeDeclarationOrRule()
	}
}

func (b *builder) consumeComment() {
	b.scratch = append(b.scratch, Node{Span: b.tokens[b.pos].Span, Kind: CommentNode})
	b.pos++
}

func (b *builder) consumeDeclarationOrRule() {
	start, reported, tooDeep := b.pos, len(b.errors), b.tooDeep

	if b.consumeDeclaration() {
		return
	}

	b.pos, b.errors, b.tooDeep = start, b.errors[:reported], tooDeep

	if b.startsVariable(start) {
		b.dropStatement(start)

		return
	}

	dropped := ErrInvalidRule
	if b.tokens[start].Kind == IdentToken {
		dropped = ErrInvalidDeclaration
	}

	b.consumeQualifiedRule(b.nested() || b.dialect.TopLevelSemicolons, dropped)
}

func (b *builder) consumeProperty() {
	start, reported, tooDeep := b.pos, len(b.errors), b.tooDeep

	if b.consumeDeclaration() {
		return
	}

	b.pos, b.errors, b.tooDeep = start, b.errors[:reported], tooDeep
	b.dropStatement(start)
}

func (b *builder) dropStatement(start int) {
	for kind := b.kindAt(b.pos); !b.endsStatement(kind); kind = b.kindAt(b.pos) {
		b.consumeComponentValue()

		if kind == OpenCurlyToken {
			break
		}
	}

	b.drop(start, ErrInvalidDeclaration)
}

type value struct {
	start      int
	end        int
	components int
	flags      int
	curly      bool
	braced     bool
}

func (b *builder) consumeDeclaration() bool {
	start := b.pos
	variable := b.startsVariable(start)
	node := Node{Kind: DeclarationNode}

	if !b.consumeDeclarationName(&node, variable) {
		return false
	}

	node.Start = b.tokens[start].Start

	var found value

	switch {
	case !variable && b.isRaw(node.Name):
		found = b.consumeRawValue()
	case b.dialect.NestedProperties && !variable:
		return b.consumePropertyValue(&node)
	default:
		var ok bool
		if found, ok = b.consumeDeclarationValue(); !ok {
			return false
		}
	}

	b.keepValue(&node, &found)
	b.end(&node)
	b.scratch = append(b.scratch, node)

	return true
}

func (b *builder) consumeDeclarationValue() (value, bool) {
	first := b.nextSignificant(b.pos)
	if b.kindAt(first) == OpenCurlyToken && b.valueAfterBlock(first) {
		return value{}, false
	}

	found := b.consumeValue()

	return found, !found.braced && (!found.curly || found.components <= 1)
}

func (b *builder) consumePropertyValue(node *Node) bool {
	if !b.properties && b.kindAt(b.pos) == ColonToken {
		return false
	}

	selector := !b.properties && b.startsSelector(b.pos)

	if after := b.nextSignificant(b.pos); b.kindAt(after) == OpenCurlyToken {
		b.pos = after
		b.consumeNestedProperties(node)

		return true
	}

	found := b.consumeValue()
	if found.braced && selector {
		return false
	}

	b.keepValue(node, &found)

	if found.braced {
		b.consumeNestedProperties(node)

		return true
	}

	b.end(node)
	b.scratch = append(b.scratch, *node)

	return true
}

func (b *builder) keepValue(node *Node, found *value) {
	node.Prelude = b.trimmed(found.start, found.end)

	if found.flags == 0 {
		return
	}

	node.Flags = b.allocateSpans(found.flags)
	bang := found.end

	for index := range node.Flags {
		name := b.nextSignificant(bang + 1)
		node.Flags[index] = Span{Start: b.tokens[bang].Start, End: b.tokens[name].End}
		bang = b.nextSignificant(name + 1)
	}
}

func (b *builder) isRaw(name Span) bool {
	return b.isCustomProperty(name) ||
		namesInclude(b.rawDeclarations, b.source[name.Start:name.End])
}

func (b *builder) consumeNestedProperties(node *Node) {
	b.consumeBlock(node, true)
	b.scratch = append(b.scratch, *node)
}

func (b *builder) consumeDeclarationName(node *Node, variable bool) bool {
	first := b.pos

	switch {
	case variable && b.tokens[first].Kind == VariableToken:
		b.pos++
	case variable:
		b.pos = first + namespacedVariableTokens
	case !b.consumePropertyName(first):
		return false
	default:
	}

	node.Name = Span{Start: b.tokens[first].Start, End: b.tokens[b.pos-1].End}

	b.pos = b.nextSignificant(b.pos)
	if b.kindAt(b.pos) != ColonToken {
		return false
	}

	b.pos++

	return true
}

func (b *builder) consumePropertyName(first int) bool {
	if b.startsPropertyHack(first) {
		b.pos = b.nextSignificant(first + 1)

		if b.tokens[first].Kind == HashToken {
			b.pos = first + 1
			b.consumeNameRest()

			return true
		}
	}

	if b.kindAt(b.pos) != IdentToken && !b.startsInterpolatedName(b.pos) {
		return false
	}

	if b.tokens[b.pos].Kind != InterpolationToken {
		b.pos++
	}

	b.consumeNameRest()

	name := Span{Start: b.tokens[first].Start, End: b.tokens[b.pos-1].End}
	if b.dialect.WildcardProperties && b.isCustomProperty(name) &&
		b.kindAt(b.pos) == DelimToken && b.text(b.pos) == "*" {
		b.pos++
	}

	return true
}

func (b *builder) startsPropertyHack(index int) bool {
	if !b.dialect.PropertyHacks {
		return false
	}

	switch b.tokens[index].Kind {
	case ColonToken, HashToken:
		return true
	case DelimToken:
		return b.text(index) == "*" || b.text(index) == "." || b.text(index) == "#"
	case WhitespaceToken, CommentToken, IdentToken, FunctionToken, AtKeywordToken, StringToken,
		BadStringToken, URLToken, BadURLToken, NumberToken, PercentageToken, DimensionToken,
		CDOToken, CDCToken, SemicolonToken, CommaToken, OpenSquareToken, CloseSquareToken,
		OpenParenToken, CloseParenToken, OpenCurlyToken, CloseCurlyToken, LineCommentToken,
		InterpolationToken, VariableToken, endOfTokens:
	}

	return false
}

func (b *builder) consumeNameRest() {
	if !b.dialect.Interpolation {
		return
	}

	for b.pos < len(b.tokens) {
		switch kind := b.tokens[b.pos].Kind; {
		case kind == InterpolationToken:
			b.consumeSimpleBlock()
		case kind == IdentToken, kind == DelimToken && b.text(b.pos) == "-",
			(kind == NumberToken || kind == DimensionToken) &&
				!strings.ContainsAny(b.text(b.pos), ".+"):
			b.pos++
		default:
			return
		}
	}
}

func (b *builder) startsInterpolatedName(index int) bool {
	if !b.dialect.Interpolation {
		return false
	}

	switch b.kindAt(index) {
	case IdentToken, InterpolationToken:
		return true
	case DelimToken:
		return b.text(index) == "-" && b.kindAt(index+1) == InterpolationToken
	case WhitespaceToken, CommentToken, FunctionToken, AtKeywordToken, HashToken, StringToken,
		BadStringToken, URLToken, BadURLToken, NumberToken, PercentageToken, DimensionToken,
		CDOToken, CDCToken, ColonToken, SemicolonToken, CommaToken, OpenSquareToken,
		CloseSquareToken, OpenParenToken, CloseParenToken, OpenCurlyToken, CloseCurlyToken,
		LineCommentToken, VariableToken, endOfTokens:
	}

	return false
}

func (b *builder) startsSelector(index int) bool {
	switch b.kindAt(index) {
	case IdentToken, FunctionToken, URLToken, BadURLToken:
		return true
	case WhitespaceToken, CommentToken, AtKeywordToken, HashToken, StringToken, BadStringToken,
		DelimToken, NumberToken, PercentageToken, DimensionToken, CDOToken, CDCToken, ColonToken,
		SemicolonToken, CommaToken, OpenSquareToken, CloseSquareToken, OpenParenToken,
		CloseParenToken, OpenCurlyToken, CloseCurlyToken, LineCommentToken, InterpolationToken,
		VariableToken, endOfTokens:
	}

	return b.startsInterpolatedName(index)
}

func (b *builder) startsVariable(index int) bool {
	if !b.dialect.Variables {
		return false
	}

	switch b.kindAt(index) {
	case VariableToken:
		return true
	case IdentToken:
		dot := index + 1

		return b.kindAt(dot) == DelimToken && b.text(dot) == "." &&
			b.kindAt(dot+1) == VariableToken
	case WhitespaceToken, CommentToken, FunctionToken, AtKeywordToken, HashToken, StringToken,
		BadStringToken, URLToken, BadURLToken, DelimToken, NumberToken, PercentageToken,
		DimensionToken, CDOToken, CDCToken, ColonToken, SemicolonToken, CommaToken, OpenSquareToken,
		CloseSquareToken, OpenParenToken, CloseParenToken, OpenCurlyToken, CloseCurlyToken,
		LineCommentToken, InterpolationToken, endOfTokens:
	}

	return false
}

func (b *builder) startsAtRule(index int) bool {
	return b.kindAt(index) == DelimToken && b.text(index) == "@" &&
		b.startsInterpolatedName(index+1)
}

func (b *builder) consumeRawValue() value {
	found := value{start: b.pos}

	for !b.endsStatement(b.kindAt(b.pos)) {
		b.consumeComponentValue()
	}

	found.end = b.pos
	b.findFlags(&found)

	return found
}

func (b *builder) consumeValue() value {
	found := value{start: b.pos}

	for kind := b.kindAt(b.pos); !b.endsStatement(kind); kind = b.kindAt(b.pos) {
		if isTrivia(kind) {
			b.pos++

			continue
		}

		if kind == OpenCurlyToken && found.components > 0 {
			found.braced = true

			break
		}

		found.curly = found.curly || kind == OpenCurlyToken
		found.components++

		b.consumeComponentValue()
	}

	found.end = b.pos
	b.findFlags(&found)

	return found
}

func (b *builder) valueAfterBlock(opener int) bool {
	after := b.simpleBlockEnd(opener)
	end := after

	for kind := b.kindAt(end); !b.endsStatement(kind); kind = b.kindAt(end) {
		if isOpener(kind) || isCloser(kind) {
			return true
		}

		end++
	}

	tail := value{start: after, end: end}
	b.findFlags(&tail)

	return b.previousSignificant(tail.end, after) >= 0
}

func (b *builder) simpleBlockEnd(opener int) int {
	if b.blockEnds == nil {
		b.blockEnds = matchingEnds(b.tokens)
	}

	return b.blockEnds[opener]
}

func matchingEnds(tokens []Token) []int {
	ends := make([]int, len(tokens))
	open := []int{}

	for index, token := range tokens {
		ends[index] = len(tokens)

		switch {
		case isOpener(token.Kind):
			open = append(open, index)
		case isCloser(token.Kind):
			innermost := len(open) - 1
			if innermost >= 0 && closerOf(tokens[open[innermost]].Kind) == token.Kind {
				ends[open[innermost]] = index + 1
				open = open[:innermost]
			}
		default:
		}
	}

	return ends
}

func (b *builder) findFlags(found *value) {
	for {
		name := b.previousSignificant(found.end, found.start)
		if name < 0 || !b.isFlag(name) {
			return
		}

		bang := b.previousSignificant(name, found.start)
		if bang < 0 || b.tokens[bang].Kind != DelimToken || b.text(bang) != "!" {
			return
		}

		if found.flags > 0 && b.isImportant(name) {
			return
		}

		found.end = bang
		found.flags++
		found.components -= 2
	}
}

func (b *builder) previousSignificant(index, floor int) int {
	for index--; index >= floor; index-- {
		if !isTrivia(b.tokens[index].Kind) {
			return index
		}
	}

	return -1
}

func (b *builder) nested() bool {
	return b.depth > 0
}

func (b *builder) endsStatement(kind TokenKind) bool {
	return kind == endOfTokens || kind == SemicolonToken || kind == CloseCurlyToken && b.nested()
}

func (b *builder) consumeAtRule() {
	start := b.pos
	b.pos++

	b.consumeNameRest()

	name := Span{Start: b.tokens[start].Start, End: b.tokens[b.lastSignificantBefore(b.pos)].End}
	node := Node{Span: name, Kind: AtRuleNode, Name: name}
	preludeStart := b.pos

	for {
		kind := b.kindAt(b.pos)
		if b.endsStatement(kind) {
			node.Prelude = b.trimmed(preludeStart, b.pos)
			b.end(&node)
			b.scratch = append(b.scratch, node)

			return
		}

		if kind == OpenCurlyToken {
			node.Prelude = b.trimmed(preludeStart, b.pos)
			rule := b.atRule(name)
			raw := b.rawDeclarations

			if rule.rawDeclarations != nil {
				b.rawDeclarations = rule.rawDeclarations
			}

			b.consumeBlock(&node, b.properties && rule.contents == contentsInherited)
			b.rawDeclarations = raw
			b.scratch = append(b.scratch, node)

			return
		}

		b.consumeComponentValue()
	}
}

func (b *builder) consumeQualifiedRule(stopAtSemicolon bool, dropped ErrorCode) {
	start := b.pos

	semicolon, ok := b.consumeRulePrelude(stopAtSemicolon)
	if !ok {
		b.drop(start, dropped)

		return
	}

	if b.looksLikeCustomProperty(start, b.pos) {
		b.consumeSimpleBlock()
		b.drop(start, ErrInvalidRule)

		return
	}

	if semicolon >= 0 {
		b.report(ErrInvalidRule, Span{Start: b.tokens[start].Start, End: b.tokens[semicolon].End})
	}

	node := Node{Span: Span{Start: b.tokens[start].Start}, Kind: RuleNode}
	node.Prelude = b.trimmed(start, b.pos)
	b.consumeBlock(&node, false)
	b.scratch = append(b.scratch, node)
}

func (b *builder) consumeRulePrelude(stopAtSemicolon bool) (int, bool) {
	semicolon := -1

	for {
		kind := b.kindAt(b.pos)

		switch {
		case kind == endOfTokens, kind == SemicolonToken && stopAtSemicolon,
			kind == CloseCurlyToken && b.nested():
			return semicolon, false
		case kind == OpenCurlyToken:
			return semicolon, true
		case kind == SemicolonToken:
			semicolon = b.pos
		default:
		}

		b.consumeComponentValue()
	}
}

func (b *builder) atRule(name Span) atRule {
	if b.dialect.atRules == nil {
		return atRule{}
	}

	return b.dialect.atRules(b.source[name.Start+len("@") : name.End])
}

func (b *builder) consumeBlock(node *Node, properties bool) {
	opener := b.pos
	inside := Span{Start: b.tokens[opener].End}

	if b.depth >= maxNesting {
		if b.consumeSimpleBlock() {
			inside.End = b.tokens[b.pos-1].Start
			node.End = b.tokens[b.pos-1].End
			node.Block = b.keepBlock(inside)

			return
		}

		b.endUnclosed(node, inside)

		return
	}

	b.pos++
	b.depth++
	base := len(b.scratch)
	outer := b.properties
	b.properties = properties
	b.consumeBlockContents()
	b.properties = outer
	node.Children = b.keep(b.scratch[base:])
	b.scratch = b.scratch[:base]
	b.depth--

	if b.kindAt(b.pos) == CloseCurlyToken {
		inside.End = b.tokens[b.pos].Start
		node.End = b.tokens[b.pos].End
		node.Block = b.keepBlock(inside)
		b.pos++

		return
	}

	b.report(ErrUnclosedBlock, b.tokens[opener].Span)
	b.endUnclosed(node, inside)
}

func (b *builder) endUnclosed(node *Node, inside Span) {
	last := len(b.tokens) - 1
	for b.tokens[last].Kind == WhitespaceToken {
		last--
	}

	node.End = b.tokens[last].End
	inside.End = node.End
	node.Block = b.keepBlock(inside)
}

func (b *builder) consumeComponentValue() {
	token := b.tokens[b.pos]

	switch {
	case isOpener(token.Kind):
		b.consumeSimpleBlock()
	case isCloser(token.Kind):
		b.report(ErrUnmatchedBracket, token.Span)
		b.pos++
	default:
		b.pos++
	}
}

func (b *builder) consumeSimpleBlock() bool {
	b.openers = b.openers[:0]
	b.open()

	for b.pos < len(b.tokens) {
		token := b.tokens[b.pos]

		switch {
		case isOpener(token.Kind):
			b.open()

			continue
		case isCloser(token.Kind):
			innermost := len(b.openers) - 1
			if closerOf(b.tokens[b.openers[innermost]].Kind) != token.Kind {
				b.report(ErrUnmatchedBracket, token.Span)

				break
			}

			b.openers = b.openers[:innermost]
			if innermost == 0 {
				b.pos++

				return true
			}
		default:
		}

		b.pos++
	}

	b.reportUnclosedOpeners()

	return false
}

func (b *builder) reportUnclosedOpeners() {
	for _, opener := range b.openers {
		code := ErrUnclosedBlock
		if b.tokens[opener].Kind == InterpolationToken {
			code = ErrUnclosedInterpolation
		}

		b.report(code, b.tokens[opener].Span)
	}
}

func (b *builder) open() {
	b.openers = append(b.openers, b.pos)
	if !b.tooDeep && b.depth+len(b.openers) > maxNesting {
		b.tooDeep = true
		b.report(ErrNestingTooDeep, b.tokens[b.pos].Span)
	}

	b.pos++
}

func (b *builder) drop(start int, code ErrorCode) {
	last := b.lastSignificantBefore(b.pos)
	b.report(code, Span{Start: b.tokens[start].Start, End: b.tokens[last].End})

	b.pos = last + 1
}

func (b *builder) end(node *Node) {
	if b.kindAt(b.pos) == SemicolonToken {
		node.End = b.tokens[b.pos].End
		b.pos++

		return
	}

	last := b.lastSignificantBefore(b.pos)
	node.End = b.tokens[last].End
	b.pos = last + 1
}

func (b *builder) lastSignificantBefore(index int) int {
	last := index - 1
	for isTrivia(b.tokens[last].Kind) {
		last--
	}

	return last
}

func (b *builder) nextSignificant(index int) int {
	for index < len(b.tokens) && isTrivia(b.tokens[index].Kind) {
		index++
	}

	return index
}

func (b *builder) trimmed(start, end int) []Token {
	for start < end && isTrivia(b.tokens[start].Kind) {
		start++
	}

	for end > start && isTrivia(b.tokens[end-1].Kind) {
		end--
	}

	if start == end {
		return nil
	}

	return b.tokens[start:end:end]
}

func (b *builder) looksLikeCustomProperty(start, end int) bool {
	name := b.nextSignificant(start)
	if name >= end || b.tokens[name].Kind != IdentToken ||
		!b.isCustomProperty(b.tokens[name].Span) {
		return false
	}

	colon := b.nextSignificant(name + 1)

	return colon < end && b.tokens[colon].Kind == ColonToken
}

func (b *builder) isCustomProperty(name Span) bool {
	text := b.source[name.Start:name.End]
	if strings.IndexByte(text, '\\') >= 0 {
		text = Unescape(text)
	}

	return strings.HasPrefix(text, "--")
}

func (b *builder) isFlag(index int) bool {
	if b.tokens[index].Kind != IdentToken {
		return false
	}

	if b.dialect.Flags == nil {
		return b.isImportant(index)
	}

	return namesInclude(b.dialect.Flags, b.text(index))
}

func (b *builder) isImportant(index int) bool {
	return equalFoldASCII(Unescape(b.text(index)), importantFlag)
}

func (b *builder) kindAt(index int) TokenKind {
	if index >= len(b.tokens) {
		return endOfTokens
	}

	return b.tokens[index].Kind
}

func (b *builder) text(index int) string {
	return b.source[b.tokens[index].Start:b.tokens[index].End]
}

func (b *builder) report(code ErrorCode, span Span) {
	b.errors = append(b.errors, Error{Span: span, Code: code})
}

func (b *builder) keep(nodes []Node) []Node {
	if len(nodes) == 0 {
		return nil
	}

	if len(b.nodeChunk) < len(nodes) {
		b.nodeChunk = make([]Node, max(len(b.tokens)/tokensPerNode, minimumChunk, len(nodes)))
	}

	kept := b.nodeChunk[:len(nodes):len(nodes)]
	copy(kept, nodes)
	b.nodeChunk = b.nodeChunk[len(nodes):]

	return kept
}

func (b *builder) allocateSpans(count int) []Span {
	if len(b.spanChunk) < count {
		b.spanChunk = make([]Span, max(len(b.tokens)/tokensPerSpan, minimumChunk, count))
	}

	spans := b.spanChunk[:count:count]
	b.spanChunk = b.spanChunk[count:]

	return spans
}

func (b *builder) keepBlock(span Span) *Span {
	block := &b.allocateSpans(1)[0]
	*block = span

	return block
}
