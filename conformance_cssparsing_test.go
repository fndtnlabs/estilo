package estilo_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/fndtnlabs/estilo"
)

const (
	errorItem   = "error"
	invalidItem = "invalid"
	emptyItem   = "empty"
)

type parsingCase struct {
	file  string
	index int
	input string
	want  any
}

func (p *parsingCase) key() string {
	return fmt.Sprintf("%s %d %s", p.file, p.index, jsonText(p.input))
}

func TestConformanceCSSParsing(t *testing.T) {
	t.Parallel()

	projections := map[string]func(string) any{
		"stylesheet.json":           projectStylesheet,
		"rule_list.json":            projectStylesheet,
		"one_rule.json":             projectOneRule,
		"declaration_list.json":     projectContents,
		"blocks_contents.json":      projectContents,
		"one_declaration.json":      projectOneDeclaration,
		"component_value_list.json": projectComponentValues,
		"one_component_value.json":  projectOneComponentValue,
	}

	var found []divergence

	for _, path := range testdataPaths(t, "conformance/cssparsing/*.json") {
		file := filepath.Base(path)

		project, ok := projections[file]
		if !ok {
			t.Fatalf("%s has no projection", path)
		}

		for _, test := range parsingCases(t, path, file) {
			got := normalized(t, project(test.input))
			if !reflect.DeepEqual(got, test.want) {
				found = append(found, divergence{
					key:    test.key() + " " + jsonText(got),
					detail: "want " + jsonText(test.want),
				})
			}
		}
	}

	checkDivergences(t, "conformance/cssparsing/divergences.txt", found)
}

func parsingCases(tb testing.TB, path, file string) []parsingCase {
	tb.Helper()

	var pairs []json.RawMessage

	err := json.Unmarshal([]byte(readTestdata(tb, path)), &pairs)
	if err != nil {
		tb.Fatal(path, err)
	}

	tests := make([]parsingCase, 0, len(pairs)/2)

	for index := 0; index+1 < len(pairs); index += 2 {
		test := parsingCase{file: file, index: index / 2}

		err = json.Unmarshal(pairs[index], &test.input)
		if err != nil {
			tb.Fatal(path, err)
		}

		err = json.Unmarshal(pairs[index+1], &test.want)
		if err != nil {
			tb.Fatal(path, err)
		}

		test.want = coarseLeaves(test.want)
		tests = append(tests, test)
	}

	return tests
}

func normalized(tb testing.TB, value any) any {
	tb.Helper()

	var result any

	err := json.Unmarshal([]byte(jsonText(value)), &result)
	if err != nil {
		tb.Fatal(err)
	}

	return result
}

func jsonText(value any) string {
	var buffer bytes.Buffer

	encoder := json.NewEncoder(&buffer)
	encoder.SetEscapeHTML(false)

	err := encoder.Encode(value)
	if err != nil {
		return fmt.Sprintf("%q", err.Error())
	}

	return strings.TrimSuffix(buffer.String(), "\n")
}

type projector struct {
	document   *estilo.Document
	unfinished map[int]string
}

func newProjector(input string, dialect *estilo.Dialect) projector {
	project := projector{document: estilo.Parse(input, dialect), unfinished: map[int]string{}}

	for _, found := range project.document.Errors {
		if name := unfinishedName(found.Code); name != "" {
			project.unfinished[found.Start] = name
		}
	}

	return project
}

func unfinishedName(code estilo.ErrorCode) string {
	switch code {
	case estilo.ErrUnclosedString:
		return "eof-in-string"
	case estilo.ErrUnclosedURL:
		return "eof-in-url"
	case estilo.ErrBadString, estilo.ErrBadURL, estilo.ErrInvalidEscape, estilo.ErrUnclosedComment,
		estilo.ErrUnclosedEscape, estilo.ErrInvalidDeclaration, estilo.ErrInvalidRule,
		estilo.ErrNestingTooDeep, estilo.ErrUnclosedBlock, estilo.ErrUnmatchedBracket,
		estilo.ErrMisplacedAtRule, estilo.ErrMisplacedDeclaration, estilo.ErrMisplacedRule,
		estilo.ErrMissingBlock, estilo.ErrUnexpectedBlock, estilo.ErrUnclosedInterpolation,
		estilo.ErrInvalidExpression, estilo.ErrInvalidPrelude, estilo.ErrInvalidFlag:
	}

	return ""
}

func projectStylesheet(input string) any {
	project := newProjector(input, &estilo.Dialect{})

	return project.items()
}

func projectContents(input string) any {
	project := newProjector(
		input,
		&estilo.Dialect{TopLevelDeclarations: true, TopLevelSemicolons: true},
	)

	return project.items()
}

func projectOneRule(input string) any {
	project := newProjector(input, &estilo.Dialect{})
	items := project.items()

	switch {
	case len(items) == 0:
		return []any{errorItem, emptyItem}
	case len(items) > 1:
		return []any{errorItem, "extra-input"}
	}

	return items[0]
}

func projectOneDeclaration(input string) any {
	project := newProjector(
		input,
		&estilo.Dialect{TopLevelDeclarations: true, TopLevelSemicolons: true},
	)
	tokens := project.document.Tokens

	first := project.nextSignificant(0, len(tokens))
	if first == len(tokens) {
		return []any{errorItem, emptyItem}
	}

	nodes := project.significantNodes()
	if len(nodes) != 1 || nodes[0].Kind != estilo.DeclarationNode ||
		nodes[0].Start != tokens[first].Start {
		return []any{errorItem, invalidItem}
	}

	declaration := nodes[0]
	last := project.tokenEndingAt(declaration.End)

	if tokens[last].Kind == estilo.SemicolonToken && (len(declaration.Prelude) == 0 ||
		declaration.Prelude[len(declaration.Prelude)-1].End < declaration.End) {
		return []any{errorItem, invalidItem}
	}

	if project.nextSignificant(last+1, len(tokens)) != len(tokens) {
		return []any{errorItem, invalidItem}
	}

	return project.node(declaration)
}

func projectComponentValues(input string) any {
	project := newProjector(input, &estilo.Dialect{})

	return project.values(0, len(project.document.Tokens))
}

func projectOneComponentValue(input string) any {
	project := newProjector(input, &estilo.Dialect{})
	tokens := project.document.Tokens

	first := project.nextSignificant(0, len(tokens))
	if first == len(tokens) {
		return []any{errorItem, emptyItem}
	}

	value, next := project.component(first, len(tokens))
	if project.nextSignificant(next, len(tokens)) != len(tokens) {
		return []any{errorItem, "extra-input"}
	}

	return value
}

func (p projector) significantNodes() []*estilo.Node {
	nodes := []*estilo.Node{}

	for index := range p.document.Roots {
		if p.document.Roots[index].Kind != estilo.CommentNode {
			nodes = append(nodes, &p.document.Roots[index])
		}
	}

	return nodes
}

func (p projector) items() []any {
	type item struct {
		value any
		start int
	}

	items := []item{}
	nodes := p.significantNodes()

	for _, node := range nodes {
		items = append(items, item{value: p.node(node), start: node.Start})
	}

	for _, found := range p.document.Errors {
		if found.Code != estilo.ErrInvalidRule && found.Code != estilo.ErrInvalidDeclaration {
			continue
		}

		inside := slices.ContainsFunc(nodes, func(node *estilo.Node) bool {
			return node.Start <= found.Start && found.End <= node.End
		})
		if !inside {
			items = append(items, item{value: []any{errorItem, invalidItem}, start: found.Start})
		}
	}

	slices.SortStableFunc(items, func(left, right item) int {
		return left.start - right.start
	})

	values := make([]any, len(items))
	for index, each := range items {
		values[index] = each.value
	}

	return values
}

func (p projector) node(node *estilo.Node) any {
	switch node.Kind {
	case estilo.DeclarationNode:
		value := []any{}

		if len(node.Prelude) > 0 {
			from := p.tokenStartingAt(node.Prelude[0].Start)
			value = p.values(from, from+len(node.Prelude))
		}

		name := estilo.Unescape(p.document.Source[node.Name.Start:node.Name.End])

		return []any{"declaration", name, value, len(node.Flags) > 0}
	case estilo.AtRuleNode:
		return p.atRule(node)
	case estilo.RuleNode, estilo.CommentNode:
	}

	from := p.tokenStartingAt(node.Start)
	opener := p.tokenEndingAt(node.Block.Start)

	return []any{"qualified rule", p.values(from, opener), p.block(node, opener)}
}

func (p projector) atRule(node *estilo.Node) any {
	tokens := p.document.Tokens
	name := estilo.Unescape(p.document.Source[node.Name.Start+1 : node.Name.End])
	from := p.tokenStartingAt(node.Name.Start) + 1

	if node.Block == nil {
		end := p.tokenEndingAt(node.End) + 1
		if tokens[end-1].Kind == estilo.SemicolonToken && (len(node.Prelude) == 0 ||
			node.Prelude[len(node.Prelude)-1].End < node.End) {
			end--
		} else {
			end = p.nextSignificant(end, len(tokens))
		}

		return []any{"at-rule", name, p.values(from, end), nil}
	}

	opener := p.tokenEndingAt(node.Block.Start)

	return []any{"at-rule", name, p.values(from, opener), p.block(node, opener)}
}

func (p projector) block(node *estilo.Node, opener int) []any {
	to := len(p.document.Tokens)
	if node.End == node.Block.End+1 && p.document.Source[node.Block.End] == '}' {
		to = p.tokenEndingAt(node.End)
	}

	return p.values(opener+1, to)
}

func (p projector) tokenStartingAt(offset int) int {
	index, _ := slices.BinarySearchFunc(p.document.Tokens, offset,
		func(token estilo.Token, start int) int {
			return token.Start - start
		})

	return index
}

func (p projector) tokenEndingAt(offset int) int {
	index, _ := slices.BinarySearchFunc(p.document.Tokens, offset,
		func(token estilo.Token, end int) int {
			return token.End - end
		})

	return index
}

func (p projector) nextSignificant(index, end int) int {
	for index < end && isTrivia(p.document.Tokens[index].Kind) {
		index++
	}

	return index
}

func isTrivia(kind estilo.TokenKind) bool {
	return kind == estilo.WhitespaceToken || kind == estilo.CommentToken
}

func (p projector) values(start, end int) []any {
	values := []any{}

	for index := start; index < end; {
		if p.document.Tokens[index].Kind == estilo.CommentToken {
			index++

			continue
		}

		offset := p.document.Tokens[index].Start

		var value any

		value, index = p.component(index, end)
		values = append(values, value)

		if name, ok := p.unfinished[offset]; ok {
			values = append(values, []any{errorItem, name})
		}
	}

	return values
}

func (p projector) component(index, limit int) (any, int) {
	token := p.document.Tokens[index]
	text := p.document.Source[token.Start:token.End]

	closer, opens := closerOf(token.Kind)
	if !opens {
		return tokenValue(token.Kind, text), index + 1
	}

	end := index + 1
	for depth := []estilo.TokenKind{closer}; end < limit; end++ {
		kind := p.document.Tokens[end].Kind
		if inner, ok := closerOf(kind); ok {
			depth = append(depth, inner)
		} else if kind == depth[len(depth)-1] {
			depth = depth[:len(depth)-1]
			if len(depth) == 0 {
				break
			}
		}
	}

	head := blockHead(token.Kind, text)

	return append(head, p.values(index+1, min(end, limit))...), min(end+1, limit)
}

func closerOf(opener estilo.TokenKind) (estilo.TokenKind, bool) {
	switch opener {
	case estilo.OpenCurlyToken:
		return estilo.CloseCurlyToken, true
	case estilo.OpenSquareToken:
		return estilo.CloseSquareToken, true
	case estilo.OpenParenToken, estilo.FunctionToken:
		return estilo.CloseParenToken, true
	case estilo.WhitespaceToken, estilo.CommentToken, estilo.IdentToken, estilo.AtKeywordToken,
		estilo.HashToken, estilo.StringToken, estilo.BadStringToken, estilo.URLToken,
		estilo.BadURLToken, estilo.DelimToken, estilo.NumberToken, estilo.PercentageToken,
		estilo.DimensionToken, estilo.CDOToken, estilo.CDCToken, estilo.ColonToken,
		estilo.SemicolonToken, estilo.CommaToken, estilo.CloseSquareToken, estilo.CloseParenToken,
		estilo.CloseCurlyToken, estilo.LineCommentToken, estilo.InterpolationToken,
		estilo.VariableToken:
	}

	return opener, false
}

func blockHead(opener estilo.TokenKind, text string) []any {
	switch opener {
	case estilo.OpenCurlyToken:
		return []any{"{}"}
	case estilo.OpenSquareToken:
		return []any{"[]"}
	case estilo.OpenParenToken:
		return []any{"()"}
	case estilo.FunctionToken:
		return []any{"function", estilo.Unescape(strings.TrimSuffix(text, "("))}
	case estilo.WhitespaceToken, estilo.CommentToken, estilo.IdentToken, estilo.AtKeywordToken,
		estilo.HashToken, estilo.StringToken, estilo.BadStringToken, estilo.URLToken,
		estilo.BadURLToken, estilo.DelimToken, estilo.NumberToken, estilo.PercentageToken,
		estilo.DimensionToken, estilo.CDOToken, estilo.CDCToken, estilo.ColonToken,
		estilo.SemicolonToken, estilo.CommaToken, estilo.CloseSquareToken, estilo.CloseParenToken,
		estilo.CloseCurlyToken, estilo.LineCommentToken, estilo.InterpolationToken,
		estilo.VariableToken:
	}

	return nil
}

func tokenValue(kind estilo.TokenKind, text string) any {
	switch kind {
	case estilo.IdentToken:
		return []any{"ident", estilo.Unescape(text)}
	case estilo.AtKeywordToken:
		return []any{"at-keyword", estilo.Unescape(text[1:])}
	case estilo.HashToken:
		return []any{"hash", estilo.Unescape(text[1:])}
	case estilo.StringToken, estilo.URLToken, estilo.NumberToken, estilo.PercentageToken,
		estilo.DimensionToken:
		return []any{kind.String()}
	case estilo.BadStringToken, estilo.BadURLToken, estilo.CloseCurlyToken,
		estilo.CloseSquareToken, estilo.CloseParenToken:
		return []any{errorItem, kind.String()}
	case estilo.WhitespaceToken:
		return " "
	case estilo.CommentToken, estilo.FunctionToken, estilo.DelimToken, estilo.CDOToken,
		estilo.CDCToken, estilo.ColonToken, estilo.SemicolonToken, estilo.CommaToken,
		estilo.OpenSquareToken, estilo.OpenParenToken, estilo.OpenCurlyToken,
		estilo.LineCommentToken, estilo.InterpolationToken, estilo.VariableToken:
	}

	return punctuationValue(text)
}

func coarseLeaves(value any) any {
	list, ok := value.([]any)
	if !ok || len(list) == 0 {
		return value
	}

	switch list[0] {
	case "string", "url", "number", "percentage", "dimension":
		return list[:1]
	case "hash":
		return list[:2]
	}

	result := make([]any, len(list))
	for index, each := range list {
		result[index] = coarseLeaves(each)
	}

	return result
}

func punctuationValue(text string) string {
	if text == "\x00" || !utf8.ValidString(text) {
		return "\uFFFD"
	}

	return text
}
