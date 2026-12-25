package estilo

import (
	"strings"
	"unicode/utf8"
)

func (p *scssParser) variableName() bool {
	p.skip()

	if p.kind(p.pos) != VariableToken {
		return p.fail(ErrInvalidPrelude, p.pos)
	}

	p.pos++

	return true
}

func (p *scssParser) expectKeyword(word string) bool {
	if !p.scanKeyword(word) {
		return p.fail(ErrInvalidPrelude, p.pos)
	}

	return true
}

func (c *scssChecker) eachRule(node *Node, around scssContext) {
	parser := c.preludeParser(node)

	if parser.variableName() {
		for parser.scanComma() {
			parser.variableName()
		}
	}

	if parser.expectKeyword("in") {
		parser.expression(stopNever)
		parser.expectEnd(ErrInvalidExpression)
	}

	c.finish(parser)
	c.controlBlock(node, around)
}

func (c *scssChecker) forRule(node *Node, around scssContext) {
	parser := c.preludeParser(node)

	if parser.variableName() && parser.expectKeyword("from") && parser.expression(stopForKeyword) {
		if parser.stopsAt(stopForKeyword) {
			parser.skip()
			parser.pos++
			parser.expression(stopNever)
			parser.expectEnd(ErrInvalidExpression)
		} else {
			parser.fail(ErrInvalidPrelude, parser.pos)
		}
	}

	c.finish(parser)
	c.controlBlock(node, around)
}

func (p *scssParser) callableName() (string, bool) {
	p.skip()

	if p.kind(p.pos) == URLToken {
		return p.emptyURLName()
	}

	if p.kind(p.pos) != IdentToken {
		return "", p.fail(ErrInvalidPrelude, p.pos)
	}

	p.pos++

	return Unescape(p.text(p.pos - 1)), true
}

func (p *scssParser) emptyURLName() (string, bool) {
	name, arguments, _ := strings.Cut(p.text(p.pos), "(")
	if strings.TrimSpace(strings.TrimSuffix(arguments, ")")) != "" {
		return "", p.fail(ErrInvalidPrelude, p.pos)
	}

	p.pos++

	return Unescape(name), true
}

func (c *scssChecker) mixinRule(node *Node, around scssContext) {
	parser := c.preludeParser(node)

	if name, ok := parser.callableName(); ok {
		if strings.HasPrefix(name, "--") {
			parser.fail(ErrInvalidPrelude, parser.pos-1)
		}

		parser.skip()

		if parser.kind(parser.pos) == OpenParenToken {
			parser.parameters()
		}

		parser.expectEnd(ErrInvalidPrelude)
	}

	c.finish(parser)

	inner := around
	inner.mixin, inner.noDeclarations = true, false
	c.block(node.Children, inner)
}

func (c *scssChecker) functionRule(node *Node, around scssContext) {
	if c.isCSSFunction(node) {
		c.unknownRule(node, around)

		return
	}

	if node.Block == nil {
		c.report(node.Span, ErrMissingBlock)
	}

	parser := c.preludeParser(node)
	parser.skip()
	emptyParameters := parser.kind(parser.pos) == URLToken

	if name, ok := parser.callableName(); ok {
		if isReservedFunction(name) {
			parser.fail(ErrInvalidPrelude, parser.pos-1)
		}

		if emptyParameters || parser.parameters() {
			parser.expectEnd(ErrInvalidPrelude)
		}
	}

	c.finish(parser)

	inner := around
	inner.function, inner.properties, inner.noDeclarations = true, false, false
	c.block(node.Children, inner)
}

func isReservedFunction(name string) bool {
	switch name {
	case "expression", urlWord, andWord, orWord, notWord:
		return true
	default:
		return asciiEqualFold(name, "type") || unvendor(name) == "element"
	}
}

func (c *scssChecker) includeRule(node *Node, around scssContext) {
	parser := c.preludeParser(node)
	using := parser.includePrelude()
	c.finish(parser)

	if using && node.Block == nil && !parser.failed {
		c.report(node.Span, ErrMissingBlock)
	}

	inner := around
	inner.contentBlock, inner.properties, inner.noDeclarations = true, false, false
	c.block(node.Children, inner)
}

func (p *scssParser) includePrelude() bool {
	p.skip()

	if p.kind(p.pos) == URLToken {
		return p.urlInclude()
	}

	if _, ok := p.callableName(); !ok {
		return false
	}

	if p.adjacentDelim(p.pos, ".") {
		p.pos++

		if !p.adjacentKind(p.pos, IdentToken) || isPrivate(p.text(p.pos)) {
			return p.fail(ErrInvalidPrelude, p.pos)
		}

		p.pos++
	}

	p.skip()

	if p.kind(p.pos) == OpenParenToken && !p.arguments(stopComma) {
		return false
	}

	using := p.scanKeyword("using")
	if using {
		p.parameters()
	}

	p.expectEnd(ErrInvalidPrelude)

	return using
}

func (p *scssParser) urlInclude() bool {
	token := p.tokens[p.pos]
	open := token.Start + strings.IndexByte(p.source[token.Start:token.End], '(')
	tokens, _ := tokenize(p.source, Span{Start: open, End: token.End}, &p.check.dialect)
	child := &scssParser{
		check:    p.check,
		source:   p.source,
		tokens:   splitFunctions(tokens),
		fallback: token.Span,
	}

	if child.arguments(stopComma) {
		child.expectEnd(ErrInvalidPrelude)
	}

	p.pos++

	if !p.adopt(child) {
		return false
	}

	using := p.scanKeyword("using")
	if using {
		p.parameters()
	}

	p.expectEnd(ErrInvalidPrelude)

	return using
}

func (c *scssChecker) contentRule(node *Node, _ scssContext) {
	parser := c.preludeParser(node)
	parser.skip()

	if parser.kind(parser.pos) == OpenParenToken {
		parser.arguments(stopComma)
	}

	parser.expectEnd(ErrInvalidPrelude)
	c.finish(parser)
}

func (c *scssChecker) extendRule(node *Node, _ scssContext) {
	parser := c.preludeParser(node)

	for parser.pos < len(parser.tokens) && !parser.failed && !parser.isDelim(parser.pos, "!") {
		parser.rawToken()
	}

	if parser.isDelim(parser.pos, "!") {
		if !asciiEqualFold(parser.flagName(parser.pos), "optional") {
			parser.failFlag(parser.pos)
		}

		parser.pos += flagTokens
	}

	parser.expectEnd(ErrInvalidPrelude)
	c.finish(parser)
}

func (c *scssChecker) atRootRule(node *Node, around scssContext) {
	parser := c.preludeParser(node)
	parser.skip()

	inner := around
	inner.properties = false

	switch {
	case parser.kind(parser.pos) == OpenParenToken:
		parser.atRootQuery()

		inner.noDeclarations = !around.allowsDeclarations()
	case parser.pos >= len(parser.tokens):
		inner.noDeclarations = !around.allowsDeclarations()
	default:
		parser.rawSelector()

		inner.styleRule, inner.noDeclarations = true, false
	}

	c.finish(parser)
	c.block(node.Children, inner)
}

func (p *scssParser) atRootQuery() bool {
	p.pos++

	if !p.expression(stopNever) {
		return false
	}

	if p.kind(p.pos) == ColonToken {
		p.pos++

		if !p.expression(stopNever) {
			return false
		}
	}

	return p.expect(CloseParenToken) && p.expectEnd(ErrInvalidPrelude)
}

func (c *scssChecker) charsetRule(node *Node) {
	parser := c.preludeParser(node)
	parser.skip()

	if c.name(node) != "@charset" || parser.kind(parser.pos) != StringToken {
		parser.fail(ErrInvalidPrelude, parser.pos)
	}

	parser.pos++

	if parser.kind(parser.pos) == WhitespaceToken {
		parser.fail(ErrInvalidPrelude, parser.pos-1)
	}

	parser.expectEnd(ErrInvalidPrelude)
	c.finish(parser)

	if node.Block != nil && !parser.failed {
		c.report(node.Span, ErrUnexpectedBlock)
	}
}

func (c *scssChecker) mozDocumentRule(node *Node, around scssContext) {
	parser := c.preludeParser(node)

	for !parser.failed {
		parser.skip()

		if !parser.documentFunction() {
			break
		}

		if !parser.scanComma() {
			parser.expectEnd(ErrInvalidPrelude)

			break
		}
	}

	c.finish(parser)
	c.block(node.Children, around)
}

func (p *scssParser) documentFunction() bool {
	index := p.pos

	switch {
	case p.kind(index) == InterpolationToken:
		return p.interpolation()
	case p.kind(index) == URLToken:
		name, _, _ := strings.Cut(p.text(index), "(")
		if name = Unescape(name); name != urlWord && name != urlPrefixWord {
			return p.fail(ErrInvalidPrelude, index)
		}

		p.pos++

		return p.embedded(index)
	case !p.adjacentKind(index+1, OpenParenToken):
		return p.fail(ErrInvalidPrelude, index)
	}

	switch Unescape(p.text(index)) {
	case "regexp":
		p.pos++

		return p.regexpArgument()
	case urlWord, urlPrefixWord, "domain":
		p.pos++

		return p.documentArgument()
	default:
		return p.fail(ErrInvalidPrelude, index)
	}
}

func (p *scssParser) documentArgument() bool {
	open := p.pos
	closer := p.matchingParen(open)

	if closer < len(p.tokens) && p.isRawURL(p.tokens[open].End, p.tokens[closer].Start) {
		return p.rawArguments(rawOptions{})
	}

	p.pos++
	p.skip()

	return p.quotedArgument()
}

func (p *scssParser) regexpArgument() bool {
	p.pos++

	return p.quotedArgument()
}

func (p *scssParser) quotedArgument() bool {
	if p.kind(p.pos) != StringToken || p.kind(p.pos+1) != CloseParenToken {
		return p.fail(ErrInvalidPrelude, p.pos)
	}

	p.pos++
	p.embedded(p.pos - 1)
	p.pos++

	return !p.failed
}

func (p *scssParser) matchingParen(open int) int {
	depth := 0

	for index := open; index < len(p.tokens); index++ {
		switch p.kind(index) {
		case OpenParenToken, OpenSquareToken, OpenCurlyToken,
			InterpolationToken:
			depth++
		case CloseParenToken, CloseSquareToken, CloseCurlyToken:
			depth--
			if depth == 0 {
				return index
			}
		case WhitespaceToken, CommentToken, IdentToken, FunctionToken, AtKeywordToken, HashToken,
			StringToken, BadStringToken, URLToken, BadURLToken, DelimToken, NumberToken,
			PercentageToken, DimensionToken, CDOToken, CDCToken, ColonToken, SemicolonToken,
			CommaToken, LineCommentToken, VariableToken, endOfTokens:
		}
	}

	return len(p.tokens)
}

func (p *scssParser) isRawURL(start, end int) bool {
	text := strings.TrimLeft(p.source[start:end], whitespaceBytes)
	start = end - len(text)

	for index := 0; index < len(text); index++ {
		switch character := text[index]; {
		case character == '\\':
			index++
		case strings.HasPrefix(text[index:], "#{"):
			tokens, _ := p.check.interpolations.tokens(start+index, end)
			index = tokens[len(tokens)-1].End - start - 1
		case strings.IndexByte(whitespaceBytes, character) >= 0:
			return strings.TrimLeft(text[index:], whitespaceBytes) == ""
		case !isURLByte(character):
			return false
		default:
		}
	}

	return true
}

func isURLByte(character byte) bool {
	return character == '!' || character == '%' || character == '&' || character == '#' ||
		'*' <= character && character <= '~' || character >= utf8.RuneSelf
}
