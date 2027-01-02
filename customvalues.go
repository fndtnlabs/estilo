package estilo

import "strings"

type customPhase uint8

const (
	outsideCustomName customPhase = iota
	inCustomName
	afterCustomName
)

type customValues struct {
	openers        []TokenKind
	interpolations int
	inside         int
	phase          customPhase
	statement      bool
	value          bool
}

func (t *tokenizer) tokenizeStatements() {
	values := customValues{statement: true}

	for t.pos < len(t.source) {
		token := t.appendToken()

		if values.value {
			values.inValue(token.Kind)
		} else {
			values.outside(token.Kind, t.source[token.Start:token.End])
		}

		t.raw = values.value && values.inside == 0
	}
}

func (v *customValues) outside(kind TokenKind, text string) {
	switch {
	case isTrivia(kind):
		if v.phase == inCustomName && v.interpolations == 0 {
			v.phase = afterCustomName
		}
	case v.interpolations > 0:
		v.inInterpolation(kind)
	case !v.continuesName(kind, text):
		v.next(kind, text)
	default:
	}
}

func (v *customValues) next(kind TokenKind, text string) {
	v.phase = outsideCustomName

	if kind == InterpolationToken {
		v.interpolations++
	}

	if v.statement && kind == IdentToken && strings.HasPrefix(Unescape(text), "--") {
		v.phase = inCustomName
	}

	v.statement = kind == OpenCurlyToken || kind == CloseCurlyToken || kind == SemicolonToken
}

func (v *customValues) inInterpolation(kind TokenKind) {
	switch kind {
	case InterpolationToken, OpenCurlyToken:
		v.interpolations++
	case CloseCurlyToken:
		v.interpolations--
	case WhitespaceToken, CommentToken, IdentToken, FunctionToken, AtKeywordToken, HashToken,
		StringToken, BadStringToken, URLToken, BadURLToken, DelimToken, NumberToken,
		PercentageToken, DimensionToken, CDOToken, CDCToken, ColonToken, SemicolonToken, CommaToken,
		OpenSquareToken, CloseSquareToken, OpenParenToken, CloseParenToken, LineCommentToken,
		VariableToken, endOfTokens:
	}
}

func (v *customValues) continuesName(kind TokenKind, text string) bool {
	if v.phase == outsideCustomName {
		return false
	}

	if kind == ColonToken {
		v.phase = outsideCustomName
		v.value = true
		v.statement = false
		v.openers = v.openers[:0]

		return true
	}

	if v.phase != inCustomName {
		return false
	}

	switch kind {
	case IdentToken, NumberToken, DimensionToken:
		return true
	case InterpolationToken:
		v.interpolations++

		return true
	case DelimToken:
		return text == "-" || text == "*"
	case WhitespaceToken, CommentToken, FunctionToken, AtKeywordToken, HashToken, StringToken,
		BadStringToken, URLToken, BadURLToken, PercentageToken, CDOToken, CDCToken, ColonToken,
		SemicolonToken, CommaToken, OpenSquareToken, CloseSquareToken, OpenParenToken,
		CloseParenToken, OpenCurlyToken, CloseCurlyToken, LineCommentToken, VariableToken,
		endOfTokens:
	}

	return false
}

func (v *customValues) inValue(kind TokenKind) {
	switch {
	case isOpener(kind):
		v.openers = append(v.openers, kind)
		if kind == InterpolationToken {
			v.inside++
		}
	case isCloser(kind):
		v.close(kind)
	case kind == SemicolonToken && len(v.openers) == 0:
		v.value = false
		v.statement = true
	default:
	}
}

func (v *customValues) close(kind TokenKind) {
	innermost := len(v.openers) - 1
	if innermost < 0 {
		v.value = false
		v.statement = kind == CloseCurlyToken

		return
	}

	opener := v.openers[innermost]
	if closerOf(opener) != kind {
		return
	}

	v.openers = v.openers[:innermost]
	if opener == InterpolationToken {
		v.inside--
	}
}
