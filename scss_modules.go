package estilo

import (
	"net/url"
	"strings"
)

const minPlainImportLength = 5

func (c *scssChecker) useRule(node *Node, _ scssContext) {
	parser := c.preludeParser(node)
	parser.usePrelude()
	c.finish(parser)
}

func (p *scssParser) usePrelude() {
	location, ok := p.location()
	if !ok {
		return
	}

	switch {
	case p.scanKeyword("as"):
		p.skip()

		if p.kind(p.pos) != IdentToken && !p.isDelim(p.pos, "*") {
			p.fail(ErrInvalidPrelude, p.pos)
		}

		p.pos++
	case !isIdentifier(defaultNamespace(location)):
		p.fail(ErrInvalidPrelude, p.pos-1)
	default:
	}

	p.configuration(p.configured)
	p.expectEnd(ErrInvalidPrelude)
}

func (c *scssChecker) forwardRule(node *Node, _ scssContext) {
	parser := c.preludeParser(node)
	parser.forwardPrelude()
	c.finish(parser)
}

func (p *scssParser) forwardPrelude() {
	if _, ok := p.location(); !ok {
		return
	}

	if p.scanKeyword("as") {
		p.skip()

		if p.kind(p.pos) != IdentToken || !p.adjacentDelim(p.pos+1, "*") {
			p.fail(ErrInvalidPrelude, p.pos)
		}

		p.pos += prefixTokens
	}

	if p.scanKeyword("show") || p.scanKeyword("hide") {
		p.members()
	}

	p.configuration(p.guardedConfigured)
	p.expectEnd(ErrInvalidPrelude)
}

func (p *scssParser) location() (string, bool) {
	p.skip()

	if p.kind(p.pos) != StringToken {
		return "", p.fail(ErrInvalidPrelude, p.pos)
	}

	location := stringValue(p.text(p.pos))
	if !isValidURL(location) {
		return "", p.fail(ErrInvalidPrelude, p.pos)
	}

	p.pos++

	return location, true
}

func stringValue(text string) string {
	body := text[1:]
	if body != "" && body[len(body)-1] == text[0] {
		body = body[:len(body)-1]
	}

	return Unescape(body)
}

func defaultNamespace(location string) string {
	path := urlPath(location)
	if path == "" {
		return ""
	}

	basename := path[strings.LastIndexByte(path, '/')+1:]
	basename = strings.TrimPrefix(basename, "_")

	if dot := strings.IndexByte(basename, '.'); dot >= 0 {
		basename = basename[:dot]
	}

	return basename
}

func urlPath(location string) string {
	parsed, err := url.Parse(location)
	if err != nil {
		return rawPath(location)
	}

	if parsed.Opaque == "" {
		return parsed.Path
	}

	opaque, err := url.PathUnescape(parsed.Opaque)
	if err != nil {
		return parsed.Opaque
	}

	return opaque
}

func rawPath(location string) string {
	if colon := strings.IndexByte(location, ':'); colon > 0 && isValidScheme(location[:colon]) {
		location = location[colon+1:]
	}

	if end := strings.IndexAny(location, "?#"); end >= 0 {
		location = location[:end]
	}

	return location
}

func isIdentifier(text string) bool {
	tokens, errors := tokenize(text, Span{End: len(text)}, &Dialect{})

	return len(errors) == 0 && len(tokens) == 1 && tokens[0].Kind == IdentToken
}

func (p *scssParser) members() bool {
	for !p.failed {
		p.skip()

		if p.kind(p.pos) != IdentToken && p.kind(p.pos) != VariableToken {
			return p.fail(ErrInvalidPrelude, p.pos)
		}

		p.pos++

		if !p.scanComma() {
			break
		}
	}

	return !p.failed
}

func (p *scssParser) configuration(configured func(names *nameSet) bool) {
	if !p.scanKeyword("with") {
		return
	}

	p.skip()

	if p.kind(p.pos) != OpenParenToken {
		p.fail(ErrInvalidPrelude, p.pos)

		return
	}

	p.pos++

	seen := p.check.nameSet()

	more := true
	for more && !p.failed {
		more = configured(&seen)
	}

	seen.release()
	p.expect(CloseParenToken)
}

func (p *scssParser) configured(names *nameSet) bool {
	start := p.next(p.pos)

	return p.variableName() && p.expect(ColonToken) && p.expression(stopComma) &&
		p.addConfigured(names, start)
}

func (p *scssParser) guardedConfigured(names *nameSet) bool {
	start := p.next(p.pos)
	if !p.variableName() || !p.expect(ColonToken) || !p.expression(stopComma) {
		return false
	}

	if p.isDelim(p.pos, "!") {
		if p.flagName(p.pos) != defaultFlag {
			return p.failFlag(p.pos)
		}

		p.pos += flagTokens
	}

	return p.addConfigured(names, start)
}

func (p *scssParser) addConfigured(names *nameSet, start int) bool {
	if !names.add(normalized(p.text(start)[len("$"):])) {
		return p.fail(ErrInvalidPrelude, start)
	}

	return p.scanComma() && p.lookingAtExpression()
}

func (c *scssChecker) importRule(node *Node, around scssContext) {
	parser := c.preludeParser(node)

	for !parser.failed {
		dynamic := parser.importArgument()
		if dynamic && (around.control || around.mixin) {
			parser.fail(ErrMisplacedAtRule, 0)
			parser.err.Span = node.Span
		}

		if !parser.scanComma() {
			break
		}
	}

	parser.expectEnd(ErrInvalidPrelude)
	c.finish(parser)
}

func (p *scssParser) importArgument() bool {
	p.skip()

	index := p.pos

	switch {
	case p.kind(index) == URLToken:
		p.pos++
		p.embedded(index)
	case p.keyword(index, urlWord) && p.adjacentKind(index+1, OpenParenToken):
		p.pos++
		p.arguments(stopFunctionArgument)
	case p.kind(index) == StringToken:
		p.pos++
		p.skip()

		location := stringValue(p.text(index))
		dynamic := !p.importModifiers() && !isPlainImport(location)

		if dynamic && !isValidImportURL(location) {
			p.fail(ErrInvalidPrelude, index)
		}

		return dynamic
	default:
		p.fail(ErrInvalidPrelude, index)
	}

	p.skip()
	p.importModifiers()

	return false
}

func isPlainImport(location string) bool {
	return len(location) >= minPlainImportLength && (strings.HasSuffix(location, ".css") ||
		strings.HasPrefix(location, "//") || strings.HasPrefix(location, "http://") ||
		strings.HasPrefix(location, "https://"))
}

func isValidImportURL(location string) bool {
	switch {
	case strings.HasPrefix(location, `\\`):
		return isValidUNCHost(location)
	case strings.HasPrefix(location, `\`), len(location) >= len(`C:\`) && isLetter(location[0]) &&
		location[1] == ':' && (location[2] == '/' || location[2] == '\\'):
		return true
	default:
		return isValidURL(location)
	}
}

func (p *scssParser) importModifiers() bool {
	p.skip()

	if !p.startsInterpolatedIdentifier(p.pos) && p.kind(p.pos) != OpenParenToken {
		return false
	}

	for !p.failed {
		p.skip()

		switch {
		case p.startsInterpolatedIdentifier(p.pos):
			if p.importModifier() {
				return true
			}
		case p.kind(p.pos) == OpenParenToken:
			p.mediaQueryList()

			return true
		default:
			return true
		}
	}

	return true
}

func (p *scssParser) importModifier() bool {
	found, ok := p.interpolatedIdentifier()
	if !ok {
		return true
	}

	name := Unescape(found.plain)

	if !asciiEqualFold(name, andWord) && p.adjacentKind(p.pos, OpenParenToken) {
		p.pos++

		if asciiEqualFold(name, supportsName) {
			p.importSupports()
		} else {
			p.rawValue(rawOptions{semicolons: true})
		}

		p.expect(CloseParenToken)

		return false
	}

	if !p.scanComma() {
		return false
	}

	p.mediaQueryList()

	return true
}

func (p *scssParser) startsInterpolatedIdentifier(index int) bool {
	switch p.kind(index) {
	case IdentToken, InterpolationToken:
		return true
	case DelimToken:
		return p.isDelim(index, "-") && p.adjacentKind(index+1, InterpolationToken) ||
			p.isNonASCIIDelim(index)
	case WhitespaceToken, CommentToken, FunctionToken, AtKeywordToken, HashToken, StringToken,
		BadStringToken, URLToken, BadURLToken, NumberToken, PercentageToken, DimensionToken,
		CDOToken, CDCToken, ColonToken, SemicolonToken, CommaToken, OpenSquareToken,
		CloseSquareToken, OpenParenToken, CloseParenToken, OpenCurlyToken, CloseCurlyToken,
		LineCommentToken, VariableToken, endOfTokens:
	}

	return false
}
