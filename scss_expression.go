package estilo

import (
	"strings"
)

type stop uint8

const (
	stopNever stop = iota
	stopComma
	stopFunctionArgument
	stopComparison
	stopForKeyword
)

const (
	minHexDigits   = 3
	maxRangeDigits = 6
)

func (p *scssParser) stopsAt(until stop) bool {
	index := p.next(p.pos)

	switch until {
	case stopComma, stopFunctionArgument:
		return p.kind(index) == CommaToken
	case stopComparison:
		if p.isDelim(index, "=") {
			return !p.adjacentDelim(index+1, "=")
		}

		return p.isDelim(index, "<") || p.isDelim(index, ">")
	case stopForKeyword:
		return p.keyword(index, "to") || p.keyword(index, "through")
	case stopNever:
	}

	return false
}

type progress uint8

const (
	ended progress = iota
	afterOperand
	afterComma
)

func (p *scssParser) expression(until stop) bool {
	if !p.descend() {
		return false
	}

	defer p.ascend()

	p.skip()

	if p.stopsAt(until) {
		return p.fail(ErrInvalidExpression, p.pos)
	}

	for state := p.operand(); state != ended && !p.failed; {
		p.skip()

		if p.pos >= len(p.tokens) || p.stopsAt(until) {
			break
		}

		state = p.continuation(state, until)
	}

	return !p.failed
}

func (p *scssParser) operand() progress {
	p.single()

	return afterOperand
}

func (p *scssParser) continuation(previous progress, until stop) progress {
	index := p.pos

	switch p.kind(index) {
	case CommaToken:
		if previous != afterOperand {
			p.fail(ErrInvalidExpression, index)
		}

		p.pos++

		return afterComma
	case DelimToken:
		return p.delimContinuation(previous, until)
	case IdentToken:
		if p.isOperatorKeyword(index) {
			return p.operator(previous)
		}

		return p.operand()
	case WhitespaceToken, CommentToken, FunctionToken, AtKeywordToken, HashToken, StringToken,
		BadStringToken, URLToken, BadURLToken, NumberToken, PercentageToken, DimensionToken,
		CDOToken, CDCToken, ColonToken, SemicolonToken, OpenSquareToken, CloseSquareToken,
		OpenParenToken, CloseParenToken, OpenCurlyToken, CloseCurlyToken, LineCommentToken,
		InterpolationToken, VariableToken, endOfTokens:
	}

	if !p.startsOperand(index) {
		return ended
	}

	return p.operand()
}

func (p *scssParser) startsOperand(index int) bool {
	switch p.kind(index) {
	case OpenParenToken, OpenSquareToken, VariableToken, StringToken,
		BadStringToken, URLToken, BadURLToken, HashToken,
		InterpolationToken, NumberToken, PercentageToken, DimensionToken,
		IdentToken:
		return true
	case WhitespaceToken, CommentToken, FunctionToken, AtKeywordToken, DelimToken, CDOToken,
		CDCToken, ColonToken, SemicolonToken, CommaToken, CloseSquareToken, CloseParenToken,
		OpenCurlyToken, CloseCurlyToken, LineCommentToken, endOfTokens:
	}

	return false
}

func (p *scssParser) isOperatorKeyword(index int) bool {
	name := Unescape(p.text(index))

	return name[0] == 'a' && strings.EqualFold(name, andWord) ||
		name[0] == 'o' && strings.EqualFold(name, orWord)
}

func (p *scssParser) delimContinuation(previous progress, until stop) progress {
	index := p.pos

	switch p.text(index) {
	case "=":
		return p.equals(previous, until)
	case "!":
		return p.bang(previous)
	case "%":
		return p.modulo(previous)
	case "<", ">", "*":
		return p.binary(previous)
	default:
		return p.signedContinuation(previous)
	}
}

func (p *scssParser) binary(previous progress) progress {
	if p.text(p.pos) != "*" && p.adjacentDelim(p.pos+1, "=") {
		p.pos++
	}

	return p.operator(previous)
}

func (p *scssParser) signedContinuation(previous progress) progress {
	index := p.pos

	switch p.text(index) {
	case "+", "/":
		return p.signOrOperator(previous)
	case "-":
		return p.minus(previous)
	case ".":
		return p.dot()
	default:
		if p.isNonASCIIDelim(index) || p.isDelim(index, "&") || p.isDelim(index, "$") ||
			p.isDelim(index, "#") {
			return p.operand()
		}

		return ended
	}
}

func (p *scssParser) signOrOperator(previous progress) progress {
	if previous != afterOperand {
		return p.operand()
	}

	return p.operator(previous)
}

func (p *scssParser) dot() progress {
	if !p.adjacentDelim(p.pos+1, ".") {
		p.fail(ErrInvalidExpression, p.pos)
	}

	return ended
}

func (p *scssParser) equals(previous progress, until stop) progress {
	index := p.pos
	if p.adjacentDelim(index+1, "=") {
		p.pos++

		return p.operator(previous)
	}

	if until != stopFunctionArgument {
		p.fail(ErrInvalidExpression, index)

		return ended
	}

	return p.operator(previous)
}

func (p *scssParser) bang(previous progress) progress {
	index := p.pos
	if p.adjacentDelim(index+1, "=") {
		p.pos++

		return p.operator(previous)
	}

	if !p.startsImportant(index) {
		return ended
	}

	return p.operand()
}

func (p *scssParser) startsImportant(bang int) bool {
	next := bang + 1
	if next >= len(p.tokens) {
		return false
	}

	if p.kind(next) == WhitespaceToken {
		return true
	}

	if p.kind(next) != IdentToken {
		return false
	}

	first := Unescape(p.text(next))[0]

	return first == 'i' || first == 'I'
}

func (p *scssParser) minus(previous progress) progress {
	index := p.pos

	switch {
	case p.adjacentDelim(index+1, "."):
		p.fail(ErrInvalidExpression, index)

		return ended
	case p.adjacentKind(index+1, InterpolationToken), previous != afterOperand:
		return p.operand()
	default:
		return p.operator(previous)
	}
}

func (p *scssParser) operator(previous progress) progress {
	if !p.consumeOperator(previous) {
		return ended
	}

	return p.operand()
}

func (p *scssParser) modulo(previous progress) progress {
	if !p.consumeOperator(previous) {
		return ended
	}

	if !p.lookingAtExpression() {
		return afterOperand
	}

	return p.operand()
}

func (p *scssParser) consumeOperator(previous progress) bool {
	if previous != afterOperand {
		return p.fail(ErrInvalidExpression, p.pos)
	}

	p.pos++
	p.skip()

	return true
}

func (p *scssParser) lookingAtExpression() bool {
	index := p.next(p.pos)
	if p.startsOperand(index) {
		return true
	}

	if p.kind(index) != DelimToken {
		return false
	}

	switch p.text(index) {
	case ".":
		return !p.adjacentDelim(index+1, ".")
	case "!":
		return index+1 >= len(p.tokens) || p.startsImportant(index)
	case "/", "+", "-", "$", "&", "%", "#":
		return true
	default:
		return p.isNonASCIIDelim(index)
	}
}

func (p *scssParser) single() bool {
	p.skip()

	switch p.kind(p.pos) {
	case OpenParenToken:
		return p.parentheses()
	case OpenSquareToken:
		return p.bracketed()
	case HashToken:
		return p.hash()
	case NumberToken, PercentageToken, DimensionToken:
		return p.number()
	case IdentToken, InterpolationToken:
		if p.startsUnicodeRange(p.pos) {
			return p.unicodeRange()
		}

		return p.identifierLike()
	case DelimToken:
		return p.singleDelim()
	case WhitespaceToken, CommentToken, FunctionToken, AtKeywordToken, StringToken, BadStringToken,
		URLToken, BadURLToken, CDOToken, CDCToken, ColonToken, SemicolonToken, CommaToken,
		CloseSquareToken, CloseParenToken, OpenCurlyToken, CloseCurlyToken, LineCommentToken,
		VariableToken, endOfTokens:
	}

	return p.literal()
}

func (p *scssParser) literal() bool {
	index := p.pos

	switch p.kind(index) {
	case StringToken, URLToken:
		p.pos++

		return p.embedded(index)
	case VariableToken, BadStringToken, BadURLToken:
		p.pos++

		return true
	case WhitespaceToken, CommentToken, IdentToken, FunctionToken, AtKeywordToken, HashToken,
		DelimToken, NumberToken, PercentageToken, DimensionToken, CDOToken, CDCToken, ColonToken,
		SemicolonToken, CommaToken, OpenSquareToken, CloseSquareToken, OpenParenToken,
		CloseParenToken, OpenCurlyToken, CloseCurlyToken, LineCommentToken, InterpolationToken,
		endOfTokens:
	}

	return p.fail(ErrInvalidExpression, index)
}

func (p *scssParser) singleDelim() bool {
	index := p.pos

	switch p.text(index) {
	case "&", "%":
		p.pos++

		return true
	case "/":
		return p.unary()
	case "+", "-":
		if p.adjacentDelim(index+1, ".") {
			return p.fail(ErrInvalidExpression, index)
		}

		if p.text(index) == "-" && p.adjacentKind(index+1, InterpolationToken) {
			return p.identifierLike()
		}

		return p.unary()
	case "!":
		return p.important()
	default:
		if p.isNonASCIIDelim(index) {
			return p.identifierLike()
		}

		return p.fail(ErrInvalidExpression, index)
	}
}

func (p *scssParser) unary() bool {
	p.pos++

	return p.single()
}

func (p *scssParser) important() bool {
	p.pos++
	p.skip()

	if p.kind(p.pos) != IdentToken ||
		!strings.EqualFold(Unescape(p.text(p.pos)), "important") {
		return p.fail(ErrInvalidExpression, p.pos)
	}

	p.pos++

	return true
}

func (p *scssParser) parentheses() bool {
	p.pos++
	p.skip()

	if !p.lookingAtExpression() {
		return p.expect(CloseParenToken)
	}

	if !p.expression(stopComma) {
		return false
	}

	switch p.kind(p.pos) {
	case ColonToken:
		p.pos++

		return p.mapPairs()
	case CommaToken:
		p.pos++

		return p.listItems()
	case WhitespaceToken, CommentToken, IdentToken, FunctionToken, AtKeywordToken, HashToken,
		StringToken, BadStringToken, URLToken, BadURLToken, DelimToken, NumberToken,
		PercentageToken, DimensionToken, CDOToken, CDCToken, SemicolonToken, OpenSquareToken,
		CloseSquareToken, OpenParenToken, CloseParenToken, OpenCurlyToken, CloseCurlyToken,
		LineCommentToken, InterpolationToken, VariableToken, endOfTokens:
	}

	return p.expect(CloseParenToken)
}

func (p *scssParser) listItems() bool {
	for p.lookingAtExpression() {
		if !p.expression(stopComma) {
			return false
		}

		if p.kind(p.pos) != CommaToken {
			break
		}

		p.pos++
	}

	return p.expect(CloseParenToken)
}

func (p *scssParser) mapPairs() bool {
	if !p.expression(stopComma) {
		return false
	}

	for p.kind(p.pos) == CommaToken {
		p.pos++

		if !p.lookingAtExpression() {
			break
		}

		if !p.expression(stopComma) || !p.expect(ColonToken) ||
			!p.expression(stopComma) {
			return false
		}
	}

	return p.expect(CloseParenToken)
}

func (p *scssParser) bracketed() bool {
	p.pos++
	p.skip()

	if p.kind(p.pos) == CloseSquareToken {
		p.pos++

		return true
	}

	return p.expression(stopNever) && p.expect(CloseSquareToken)
}

func (p *scssParser) interpolation() bool {
	p.pos++

	return p.expression(stopNever) && p.expect(CloseCurlyToken)
}
