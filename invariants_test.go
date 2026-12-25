package estilo_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/fndtnlabs/estilo"
)

type checker struct {
	t        testing.TB
	document *estilo.Document
}

func checkDocument(tb testing.TB, document *estilo.Document) {
	tb.Helper()

	check := &checker{t: tb, document: document}
	if !check.window() {
		return
	}

	tokensCover := check.tokens()

	check.nodes(document.Roots, document.Within)
	check.errors()

	walked := walk(document.Roots, nil)
	check.iteration(walked)
	check.queries(walked)

	if !tokensCover || len(document.Errors) > 0 {
		return
	}

	check.covered(document.Within, document.Roots, []estilo.TokenKind{
		estilo.WhitespaceToken, estilo.CommentToken, estilo.SemicolonToken, estilo.CDOToken,
		estilo.CDCToken,
	})

	blockBlanks := []estilo.TokenKind{
		estilo.WhitespaceToken, estilo.CommentToken, estilo.SemicolonToken,
	}

	for _, node := range walked {
		if node.Block != nil {
			check.covered(*node.Block, node.Children, blockBlanks)
		}
	}
}

func (c *checker) window() bool {
	within := c.document.Within
	if within.Start < 0 || within.End > len(c.document.Source) || within.Start > within.End {
		c.t.Errorf("window %v is outside the source of %d bytes", within,
			len(c.document.Source))

		return false
	}

	return true
}

func (c *checker) within(what string, span, outer estilo.Span) bool {
	if span.Start < outer.Start || span.End > outer.End || span.Start > span.End {
		c.t.Errorf("%s span %v is outside %v", what, span, outer)

		return false
	}

	return true
}

func (c *checker) slice(span estilo.Span) string {
	return c.document.Source[span.Start:span.End]
}

func (c *checker) tokens() bool {
	within := c.document.Within
	offset := within.Start

	if strings.HasPrefix(c.slice(within), "\uFEFF") {
		offset += len("\uFEFF")
	}

	for index, token := range c.document.Tokens {
		if token.Start != offset {
			c.t.Errorf("token %d %s %v does not start where the one before it ends, at %d",
				index, token.Kind, token.Span, offset)

			return false
		}

		if token.End <= token.Start || token.End > within.End {
			c.t.Errorf("token %d %s %v is empty or outside the window %v", index, token.Kind,
				token.Span, within)

			return false
		}

		if token.Kind.String() == "unknown" {
			c.t.Errorf("token %d %v has unknown kind %d", index, token.Span, token.Kind)
		}

		offset = token.End
	}

	if offset != within.End {
		c.t.Errorf("tokens end at %d, the window %v at %d", offset, within, within.End)

		return false
	}

	return true
}

func (c *checker) nodes(nodes []estilo.Node, outer estilo.Span) {
	previous := outer.Start

	for index := range nodes {
		node := &nodes[index]
		if !c.within(fmt.Sprintf("%s at %d", node.Kind, node.Start), node.Span, outer) {
			continue
		}

		if node.Start < previous {
			c.t.Errorf("%s %v overlaps or precedes the node before it, ending at %d",
				node.Kind, node.Span, previous)
		}

		previous = node.End

		c.node(node)
	}
}

func (c *checker) node(node *estilo.Node) {
	what := fmt.Sprintf("%s at %d", node.Kind, node.Start)

	if node.Kind.String() == "unknown" {
		c.t.Errorf("node %v has unknown kind %d", node.Span, node.Kind)
	}

	if !c.name(what, node) {
		return
	}

	after, valid := c.prelude(what, node)
	if !valid {
		return
	}

	after, valid = c.flags(what, node, after)
	if !valid {
		return
	}

	c.block(what, node, after)
}

func (c *checker) name(what string, node *estilo.Node) bool {
	named := node.Name.Start != node.Name.End
	if named && !c.within(what+" name", node.Name, node.Span) {
		return false
	}

	switch node.Kind {
	case estilo.AtRuleNode:
		if !strings.HasPrefix(c.slice(node.Name), "@") {
			c.t.Errorf("%s has name %q, which is not an at-keyword", what,
				c.slice(node.Name))
		}
	case estilo.DeclarationNode:
		if !named {
			c.t.Errorf("%s has an empty name", what)
		}
	case estilo.RuleNode, estilo.CommentNode:
		if named {
			c.t.Errorf("%s has name %q", what, c.slice(node.Name))
		}
	}

	return true
}

func (c *checker) prelude(what string, node *estilo.Node) (int, bool) {
	after := max(node.Start, node.Name.End)
	prelude := node.Prelude

	if len(prelude) == 0 {
		return after, true
	}

	if node.Kind == estilo.CommentNode {
		c.t.Errorf("%s has a prelude", what)
	}

	if !isSubslice(prelude, c.document.Tokens) {
		c.t.Errorf("%s has a prelude that is not a subslice of the document's tokens", what)

		return after, false
	}

	span := estilo.Span{Start: prelude[0].Start, End: prelude[len(prelude)-1].End}
	if !c.within(what+" prelude", span, node.Span) {
		return after, false
	}

	if span.Start < after {
		c.t.Errorf("%s prelude %v starts before its name ends, at %d", what, span, after)
	}

	for _, edge := range []estilo.Token{prelude[0], prelude[len(prelude)-1]} {
		if edge.Kind == estilo.WhitespaceToken || edge.Kind == estilo.CommentToken ||
			edge.Kind == estilo.LineCommentToken {
			c.t.Errorf("%s prelude %q is not trimmed", what, c.slice(span))
		}
	}

	return span.End, true
}

func isSubslice(part, tokens []estilo.Token) bool {
	index, found := slices.BinarySearchFunc(tokens, part[0].Start,
		func(token estilo.Token, start int) int {
			return token.Start - start
		})

	return found && index+len(part) <= len(tokens) && &tokens[index] == &part[0]
}

func (c *checker) flags(what string, node *estilo.Node, after int) (int, bool) {
	if len(node.Flags) > 0 && node.Kind == estilo.CommentNode {
		c.t.Errorf("%s has flags", what)
	}

	for _, flag := range node.Flags {
		if !c.within(what+" flag", flag, node.Span) {
			return after, false
		}

		if flag.Start < after {
			c.t.Errorf("%s flag %v starts before %d, the end of what precedes it", what, flag,
				after)
		}

		if !strings.HasPrefix(c.slice(flag), "!") {
			c.t.Errorf("%s flag %q does not start with !", what, c.slice(flag))
		}

		after = flag.End
	}

	return after, true
}

func (c *checker) block(what string, node *estilo.Node, after int) {
	if node.Block == nil {
		if len(node.Children) > 0 {
			c.t.Errorf("%s has children but no block", what)
		}

		return
	}

	block := *node.Block
	if !c.within(what+" block", block, node.Span) {
		return
	}

	if node.Kind == estilo.CommentNode {
		c.t.Errorf("%s has a block", what)
	}

	if block.Start <= after || c.document.Source[block.Start-1] != '{' {
		c.t.Errorf("%s block %v does not follow a { after its prelude and flags, ending at %d",
			what, block, after)
	}

	c.nodes(node.Children, block)
}

func (c *checker) errors() {
	codes := estilo.ErrorCodes()

	for _, found := range c.document.Errors {
		c.within("error "+string(found.Code), found.Span, c.document.Within)

		if !slices.Contains(codes, found.Code) {
			c.t.Errorf("error %v has code %q, which ErrorCodes does not list", found.Span,
				found.Code)
		}
	}

	if !slices.IsSortedFunc(c.document.Errors, func(left, right estilo.Error) int {
		return left.Start - right.Start
	}) {
		c.t.Errorf("errors are not sorted by start: %v", c.document.Errors)
	}
}

func walk(nodes []estilo.Node, walked []*estilo.Node) []*estilo.Node {
	for index := range nodes {
		walked = append(walked, &nodes[index])
		walked = walk(nodes[index].Children, walked)
	}

	return walked
}

func (c *checker) iteration(walked []*estilo.Node) {
	iterated := slices.Collect(c.document.All())
	if !slices.Equal(iterated, walked) {
		c.t.Errorf("All yields %d nodes, the tree holds %d", len(iterated), len(walked))
	}

	if !slices.IsSortedFunc(iterated, func(left, right *estilo.Node) int {
		return left.Start - right.Start
	}) {
		c.t.Error("All does not yield nodes in source order")
	}
}

func (c *checker) queries(walked []*estilo.Node) {
	for _, node := range walked {
		c.document.PreludeText(node)
		c.document.Normalized(node.Span)

		for call := range c.document.Calls(node.Prelude) {
			what := fmt.Sprintf("call at %d", call.Start)
			prelude := estilo.Span{
				Start: node.Prelude[0].Start,
				End:   node.Prelude[len(node.Prelude)-1].End,
			}

			c.within(what, call.Span, prelude)
			c.within(what+" name", call.Name, call.Span)
			c.within(what+" arguments", call.Arguments, call.Span)
		}
	}

	for class := range c.document.Classes() {
		c.within("class", class, c.document.Within)
	}
}

func (c *checker) covered(
	container estilo.Span,
	children []estilo.Node,
	exempt []estilo.TokenKind,
) {
	tokens := c.document.Tokens

	index, _ := slices.BinarySearchFunc(tokens, container.Start,
		func(token estilo.Token, start int) int {
			return token.Start - start
		})
	child := 0

	for ; index < len(tokens) && tokens[index].Start < container.End; index++ {
		token := tokens[index]
		for child < len(children) && children[child].End <= token.Start {
			child++
		}

		if child < len(children) && children[child].Start <= token.Start &&
			token.End <= children[child].End {
			continue
		}

		if slices.Contains(exempt, token.Kind) {
			continue
		}

		c.t.Errorf("%s token %v %q of %v is in no node, and the document has no error",
			token.Kind, token.Span, c.slice(token.Span), container)

		return
	}
}
