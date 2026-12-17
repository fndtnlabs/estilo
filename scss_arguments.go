package estilo

type argumentList struct {
	names nameSet
	rest  bool
	done  bool
}

func (p *scssParser) arguments(until stop) bool {
	list := argumentList{names: p.check.nameSet()}
	ok := p.argumentList(&list, until)
	list.names.release()

	return ok
}

func (p *scssParser) argumentList(list *argumentList, until stop) bool {
	p.pos++
	p.skip()

	for !list.done && p.lookingAtExpression() {
		if !p.argument(list, until) {
			return false
		}

		if list.done || p.kind(p.pos) != CommaToken {
			break
		}

		p.pos++
		p.skip()
	}

	return p.expect(CloseParenToken)
}

func (p *scssParser) argument(list *argumentList, until stop) bool {
	start := p.pos
	if !p.expression(until) {
		return false
	}

	variable, name := p.singleVariable(start)

	switch {
	case variable && p.kind(p.pos) == ColonToken:
		if !list.names.add(name) {
			return p.fail(ErrInvalidExpression, start)
		}

		p.pos++

		return p.expression(until)
	case p.isDelim(p.pos, "."):
		return p.restArgument(list)
	case !list.names.empty():
		return p.fail(ErrInvalidExpression, start)
	default:
		return true
	}
}

func (p *scssParser) restArgument(list *argumentList) bool {
	if !p.ellipsis() {
		return false
	}

	list.done = list.rest
	list.rest = true

	if list.done {
		p.scanComma()
	}

	return true
}

func (p *scssParser) scanComma() bool {
	p.skip()

	if p.kind(p.pos) != CommaToken {
		return false
	}

	p.pos++

	return true
}

func (p *scssParser) singleVariable(start int) (bool, string) {
	first := p.next(start)
	last := first

	if p.kind(first) == IdentToken && p.adjacentDelim(first+1, ".") {
		last = first + namespaceTokens
	}

	if p.kind(last) != VariableToken || p.next(last+1) != p.pos ||
		last != first && !p.adjacent(last) {
		return false, ""
	}

	return true, normalized(p.text(last)[len("$"):])
}

func (p *scssParser) ellipsis() bool {
	for index := p.pos; index < p.pos+ellipsisTokens; index++ {
		if !p.isDelim(index, ".") {
			return p.fail(ErrInvalidExpression, index)
		}
	}

	p.pos += ellipsisTokens

	return true
}

func (p *scssParser) parameters() bool {
	p.skip()

	if p.kind(p.pos) != OpenParenToken {
		return p.fail(ErrInvalidPrelude, p.pos)
	}

	p.pos++
	p.skip()

	seen := p.check.nameSet()

	for !p.failed && (p.kind(p.pos) == VariableToken || p.isDelim(p.pos, "$")) {
		if !p.parameter(&seen) {
			break
		}
	}

	seen.release()

	p.skip()

	if p.kind(p.pos) != CloseParenToken {
		return p.fail(ErrInvalidPrelude, p.pos)
	}

	p.pos++

	return !p.failed
}

func (p *scssParser) parameter(names *nameSet) bool {
	index := p.pos
	if p.kind(index) != VariableToken {
		return p.fail(ErrInvalidPrelude, index)
	}

	name := normalized(p.text(index)[len("$"):])
	if !names.add(name) {
		return p.fail(ErrInvalidPrelude, index)
	}

	p.pos++
	p.skip()

	switch {
	case p.kind(p.pos) == ColonToken:
		p.pos++

		if !p.expression(stopComma) {
			return false
		}
	case p.isDelim(p.pos, "."):
		if p.ellipsis() {
			p.scanComma()
		}

		return false
	default:
	}

	if !p.scanComma() {
		return false
	}

	p.skip()

	return true
}
