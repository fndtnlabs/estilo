package estilo

import (
	"strings"
)

type condition struct {
	substitution bool
	sass         bool
}

type booleanOperator uint8

const (
	noOperator booleanOperator = iota
	andOperator
	orOperator
)

func (p *scssParser) ifFunction(call ifCall) bool {
	if parsed, ok := p.check.ifCalls[call]; ok && !p.failed {
		p.restore(parsed)

		return !p.failed
	}

	p.ifCall(call)

	if p.check.legacyIfs == 0 {
		return !p.failed
	}

	if p.check.ifCalls == nil {
		p.check.ifCalls = map[ifCall]parserState{}
	}

	p.check.ifCalls[call] = p.save()

	return !p.failed
}

func (p *scssParser) ifCall(call ifCall) {
	if !call.legacy {
		p.cssIf()

		return
	}

	saved := p.save()
	p.check.legacyIfs++
	parsed := p.arguments(stopFunctionArgument)
	p.check.legacyIfs--

	if parsed || p.atEnd {
		return
	}

	p.restore(saved)
	p.cssIf()
}

func (p *scssParser) cssIf() {
	p.pos++
	p.skip()

	for !p.failed && p.kind(p.pos) != CloseParenToken {
		if !p.scanKeyword("else") {
			p.ifCondition()
		}

		if !p.expect(ColonToken) || !p.expression(stopNever) {
			return
		}

		p.skip()

		if p.kind(p.pos) != SemicolonToken {
			break
		}

		p.pos++
		p.skip()
	}

	p.expect(CloseParenToken)
}

func (p *scssParser) ifCondition() condition {
	if !p.descend() {
		return condition{}
	}

	defer p.ascend()

	p.skip()

	if p.keyword(p.pos, notWord) {
		return p.negatedCondition()
	}

	last := p.ifGroup()
	joined, operator := condition{sass: last.sass}, noOperator

	for !p.failed {
		p.skip()

		next, ok := p.ifOperator(&operator)
		if !ok || p.failed {
			break
		}

		last = next
		joined.sass = joined.sass || next.sass
	}

	if raw, found := p.rawTransition(joined, operator, last); found {
		return raw
	}

	if operator == noOperator {
		return last
	}

	return joined
}

func (p *scssParser) negatedCondition() condition {
	if !p.spacedOperator() {
		return condition{}
	}

	return condition{sass: p.ifGroup().sass}
}

func (p *scssParser) rawTransition(
	joined condition,
	operator booleanOperator,
	last condition,
) (condition, bool) {
	if p.failed {
		return condition{}, false
	}

	if p.continuesRaw(last) {
		next := p.ifGroup()
		if joined.sass || next.sass {
			p.fail(ErrInvalidExpression, p.pos)

			return condition{}, true
		}

		return p.rawCondition(operator, next), true
	}

	substitution, found := p.arbitrarySubstitution()
	if !found {
		return condition{}, false
	}

	if joined.sass {
		p.fail(ErrInvalidExpression, p.pos)

		return condition{}, true
	}

	return p.rawCondition(operator, substitution), true
}

func (p *scssParser) ifOperator(operator *booleanOperator) (condition, bool) {
	switch {
	case *operator != orOperator && p.keyword(p.pos, andWord):
		*operator = andOperator
	case *operator != andOperator && p.keyword(p.pos, orWord):
		*operator = orOperator
	default:
		return condition{}, false
	}

	if !p.spacedOperator() {
		return condition{}, false
	}

	return p.ifGroup(), !p.failed
}

func (p *scssParser) spacedOperator() bool {
	p.pos++

	if p.adjacentKind(p.pos, OpenParenToken) {
		return p.fail(ErrInvalidExpression, p.pos-1)
	}

	p.skip()

	return true
}

func (p *scssParser) continuesRaw(last condition) bool {
	kind := p.kind(p.pos)

	return last.substitution && kind != endOfTokens && kind != CloseParenToken &&
		kind != ColonToken
}

func (p *scssParser) rawCondition(operator booleanOperator, last condition) condition {
	for !p.failed {
		p.skip()

		if !p.rawOperand(&operator, &last) {
			break
		}
	}

	return condition{substitution: true}
}

func (p *scssParser) rawOperand(operator *booleanOperator, last *condition) bool {
	next, found := p.ifOperator(operator)
	conjunction := found && *operator == andOperator

	if !found && !p.failed {
		next, found = p.rawContinuation(*last)
	}

	if !found || p.failed {
		return false
	}

	if next.sass {
		return p.fail(ErrInvalidExpression, p.pos)
	}

	if !conjunction {
		*last = next
	}

	return true
}

func (p *scssParser) rawContinuation(last condition) (condition, bool) {
	if p.continuesRaw(last) {
		return p.ifGroup(), true
	}

	return p.arbitrarySubstitution()
}

func (p *scssParser) arbitrarySubstitution() (condition, bool) {
	index := p.pos

	if p.kind(index) == InterpolationToken {
		p.interpolation()

		return condition{substitution: true}, true
	}

	if p.kind(index) != IdentToken || !p.adjacentKind(index+1, OpenParenToken) ||
		!strings.HasPrefix(p.text(index), "--") && !isSubstitution(Unescape(p.text(index))) {
		return condition{}, false
	}

	p.pos++

	return condition{substitution: true}, p.rawArguments(rawOptions{semicolons: true})
}

func (p *scssParser) ifGroup() condition {
	p.skip()

	index := p.pos

	switch {
	case p.kind(index) == OpenParenToken:
		p.pos++

		inner := p.ifCondition()
		p.expect(CloseParenToken)

		return condition{sass: inner.sass}
	case p.kind(index) == IdentToken && Unescape(p.text(index)) == "sass":
		p.pos++

		if p.kind(p.pos) != OpenParenToken {
			p.fail(ErrInvalidExpression, p.pos)

			return condition{}
		}

		p.pos++
		p.expression(stopNever)
		p.expect(CloseParenToken)

		return condition{sass: true}
	default:
		return p.ifFunctionGroup()
	}
}

func (p *scssParser) ifFunctionGroup() condition {
	start := p.pos

	found, ok := p.interpolatedIdentifier()
	if !ok {
		return condition{}
	}

	paren := p.adjacentKind(p.pos, OpenParenToken)
	if found.interpolation && found.pieces == 1 && !paren {
		return condition{substitution: true}
	}

	name := Unescape(found.plain)
	if !paren || isBooleanWord(name) {
		p.fail(ErrInvalidExpression, max(start, p.pos-1))

		return condition{}
	}

	p.rawArguments(rawOptions{semicolons: true})

	return condition{substitution: strings.HasPrefix(name, "--") || isSubstitution(name)}
}

func isBooleanWord(name string) bool {
	return asciiEqualFold(name, andWord) || asciiEqualFold(name, orWord) ||
		asciiEqualFold(name, notWord)
}

func isSubstitution(name string) bool {
	return asciiEqualFold(name, "if") || asciiEqualFold(name, varWord) ||
		asciiEqualFold(name, "attr")
}
