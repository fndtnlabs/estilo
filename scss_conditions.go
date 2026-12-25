package estilo

import (
	"strings"
)

func (c *scssChecker) mediaRule(node *Node, around scssContext) {
	parser := c.preludeParser(node)
	parser.mediaQueryList()
	parser.expectEnd(ErrInvalidPrelude)
	c.finish(parser)
	c.block(node.Children, around)
}

func (p *scssParser) expectWhitespace() bool {
	if p.pos >= len(p.tokens) || !isTrivia(p.kind(p.pos)) {
		return p.fail(ErrInvalidPrelude, p.pos)
	}

	p.skip()

	return true
}

func (p *scssParser) mediaQueryList() {
	for !p.failed {
		p.skip()
		p.mediaQuery()

		if !p.scanComma() {
			break
		}
	}
}

func (p *scssParser) mediaQuery() {
	if p.kind(p.pos) == OpenParenToken {
		p.mediaInParens()
		p.mediaLogic()

		return
	}

	first, ok := p.interpolatedIdentifier()
	if !ok {
		return
	}

	if asciiEqualFold(first.plain, notWord) {
		if !p.expectWhitespace() {
			return
		}

		if !p.startsInterpolatedIdentifier(p.pos) {
			p.mediaOrInterpolation()

			return
		}
	}

	p.skip()

	if !p.startsInterpolatedIdentifier(p.pos) {
		return
	}

	p.mediaType()
}

func (p *scssParser) mediaType() {
	second, ok := p.interpolatedIdentifier()
	if !ok {
		return
	}

	if !asciiEqualFold(second.plain, andWord) && !p.scanKeyword(andWord) {
		return
	}

	if !p.expectWhitespace() {
		return
	}

	if p.keyword(p.pos, notWord) {
		p.pos++

		if p.expectWhitespace() {
			p.mediaOrInterpolation()
		}

		return
	}

	p.mediaSequence(andWord)
}

func (p *scssParser) mediaLogic() {
	switch {
	case p.scanKeyword(andWord):
		if p.expectWhitespace() {
			p.mediaSequence(andWord)
		}
	case p.scanKeyword(orWord):
		if p.expectWhitespace() {
			p.mediaSequence(orWord)
		}
	default:
	}
}

func (p *scssParser) mediaSequence(operator string) {
	for !p.failed {
		p.mediaOrInterpolation()

		if !p.scanKeyword(operator) {
			return
		}

		p.expectWhitespace()
	}
}

func (p *scssParser) mediaOrInterpolation() {
	p.skip()

	if p.kind(p.pos) == InterpolationToken {
		p.interpolation()

		return
	}

	p.mediaInParens()
}

func (p *scssParser) mediaInParens() {
	if !p.descend() {
		return
	}

	defer p.ascend()

	p.skip()

	if p.kind(p.pos) != OpenParenToken {
		p.fail(ErrInvalidPrelude, p.pos)

		return
	}

	p.pos++
	p.skip()

	switch {
	case p.kind(p.pos) == OpenParenToken:
		p.mediaInParens()
		p.mediaLogic()
	case p.keyword(p.pos, notWord):
		p.pos++

		if p.expectWhitespace() {
			p.mediaOrInterpolation()
		}
	default:
		p.mediaFeature()
	}

	p.expect(CloseParenToken)
}

func (p *scssParser) mediaFeature() {
	if !p.expression(stopComparison) {
		return
	}

	if p.kind(p.pos) == ColonToken {
		p.pos++
		p.expression(stopNever)

		return
	}

	first := p.comparison()
	if first == "" || !p.expression(stopComparison) {
		return
	}

	if first != "=" && p.isDelim(p.pos, first) {
		p.comparison()
		p.expression(stopComparison)
	}
}

func (p *scssParser) comparison() string {
	operator := p.text(p.pos)
	if !p.isDelim(p.pos, "<") && !p.isDelim(p.pos, ">") && !p.isDelim(p.pos, "=") {
		return ""
	}

	p.pos++

	if operator != "=" && p.adjacentDelim(p.pos, "=") {
		p.pos++
	}

	return operator
}

func (c *scssChecker) supportsRule(node *Node, around scssContext) {
	parser := c.preludeParser(node)
	parser.supportsCondition()
	parser.expectEnd(ErrInvalidPrelude)
	c.finish(parser)
	c.block(node.Children, around)
}

func (p *scssParser) supportsCondition() {
	if p.scanKeyword(notWord) {
		p.supportsInParens()

		return
	}

	p.supportsInParens()

	operator := ""

	for !p.failed {
		p.skip()

		if p.kind(p.pos) != IdentToken {
			return
		}

		word := asciiLower(Unescape(p.text(p.pos)))
		if operator == "" && word == orWord {
			operator = word
		} else if operator == "" {
			operator = andWord
		}

		if word != operator {
			p.fail(ErrInvalidPrelude, p.pos)

			return
		}

		p.pos++
		p.supportsInParens()
	}
}

func (p *scssParser) supportsInParens() {
	if !p.descend() {
		return
	}

	defer p.ascend()

	p.skip()

	if p.kind(p.pos) == URLToken {
		p.pos++
		p.embedded(p.pos - 1)

		return
	}

	if p.startsInterpolatedIdentifier(p.pos) {
		p.supportsFunction()

		return
	}

	if p.kind(p.pos) != OpenParenToken {
		p.fail(ErrInvalidPrelude, p.pos)

		return
	}

	open := p.pos
	p.pos++
	p.skip()

	switch {
	case p.scanKeyword(notWord):
		p.supportsInParens()
	case p.kind(p.pos) == OpenParenToken:
		p.supportsCondition()
	case p.holdsColon(open):
		p.supportsDeclaration()
	default:
		p.supportsAnything()
	}

	p.expect(CloseParenToken)
}

func (p *scssParser) supportsFunction() {
	start := p.pos

	found, ok := p.interpolatedIdentifier()
	if !ok {
		return
	}

	if asciiEqualFold(found.plain, notWord) {
		p.fail(ErrInvalidPrelude, start)

		return
	}

	if p.adjacentKind(p.pos, OpenParenToken) {
		p.rawArguments(rawOptions{semicolons: true})

		return
	}

	if !found.interpolation || found.pieces > 1 {
		p.fail(ErrInvalidPrelude, start)
	}
}

func (p *scssParser) holdsColon(open int) bool {
	if p.colonHolders == nil {
		p.colonHolders = colonHolders(p.tokens)
	}

	return p.colonHolders[open]
}

func colonHolders(tokens []Token) []bool {
	holders := make([]bool, len(tokens))
	opened := []int{}

	for index, token := range tokens {
		switch {
		case isOpener(token.Kind):
			opened = append(opened, index)
		case len(opened) == 0:
		case isCloser(token.Kind):
			opened = opened[:len(opened)-1]
		case token.Kind == ColonToken:
			holders[opened[len(opened)-1]] = true
		default:
		}
	}

	return holders
}

func (p *scssParser) supportsDeclaration() {
	nameStart := p.pos

	if !p.expression(stopNever) {
		return
	}

	if p.kind(p.pos) != ColonToken {
		p.fail(ErrInvalidPrelude, p.pos)

		return
	}

	p.pos++
	p.supportsValue(nameStart)
}

func (p *scssParser) supportsAnything() {
	if p.kind(p.pos) == URLToken {
		p.pos++
		p.embedded(p.pos - 1)
		p.rawValue(rawOptions{semicolons: true})

		return
	}

	found, ok := p.interpolatedIdentifier()
	if !ok || found.interpolation && found.pieces == 1 && p.supportsOperation() {
		return
	}

	p.rawValue(rawOptions{semicolons: true})
}

func (p *scssParser) supportsValue(nameStart int) {
	if p.kind(nameStart) == IdentToken &&
		strings.HasPrefix(p.text(nameStart), "--") && p.next(nameStart+1) == p.pos-1 {
		if !p.rawValue(rawOptions{}) {
			p.fail(ErrInvalidPrelude, p.pos)
		}

		return
	}

	p.expression(stopNever)
}

func (p *scssParser) supportsOperation() bool {
	saved := p.save()
	operator := ""

	for !p.failed {
		p.skip()

		word := asciiLower(Unescape(p.text(p.pos)))
		if p.kind(p.pos) != IdentToken || operator == "" && word != andWord && word != orWord {
			break
		}

		if operator == "" {
			operator = word
		}

		if word != operator {
			p.fail(ErrInvalidPrelude, p.pos)

			return true
		}

		p.pos++
		p.supportsInParens()
	}

	if operator == "" {
		p.restore(saved)

		return false
	}

	return true
}

func (p *scssParser) importSupports() {
	p.skip()

	switch {
	case p.scanKeyword(notWord):
		p.supportsInParens()
	case p.kind(p.pos) == OpenParenToken:
		p.supportsCondition()
	case p.startsInterpolatedIdentifier(p.pos) && p.importSupportsFunction():
	default:
		nameStart := p.next(p.pos)
		if p.expression(stopNever) && p.expect(ColonToken) {
			p.supportsValue(nameStart)
		}
	}
}

func (p *scssParser) importSupportsFunction() bool {
	saved := p.save()

	if _, ok := p.interpolatedIdentifier(); !ok || !p.adjacentKind(p.pos, OpenParenToken) {
		p.restore(saved)

		return false
	}

	p.rawArguments(rawOptions{semicolons: true})

	return true
}
