package estilo

import (
	"math"
	"strings"
)

const noBar = ordering(math.MaxInt)

type atRuleCheck struct {
	document  *Document
	atRules   func(name string) atRule
	errors    []Error
	variables bool
}

type scope struct {
	parent       string
	ruleContents blockContents
	declarations bool
	rules        bool
	atRules      bool
	topLevel     bool
	inStyleRule  bool
}

func checkAtRules(document *Document, dialect *Dialect) []Error {
	if dialect.rules.atRules == nil || len(document.Roots) == 0 {
		return nil
	}

	check := &atRuleCheck{
		document:  document,
		atRules:   dialect.rules.atRules,
		variables: dialect.Variables,
	}
	topLevel := scope{
		declarations: dialect.TopLevelDeclarations,
		rules:        true,
		atRules:      true,
		topLevel:     true,
	}
	bar := noBar

	for index := range document.Roots {
		node := &document.Roots[index]

		order := check.node(node, topLevel)
		if order == unordered {
			continue
		}

		if order >= orderLeading && bar < order {
			check.report(node, ErrMisplacedAtRule)
		}

		bar = barAfter(bar, order)
	}

	return check.errors
}

func barAfter(bar, order ordering) ordering {
	if order != orderInterleaved {
		return min(bar, order)
	}

	if bar == noBar {
		return bar
	}

	return min(bar, orderOrdinary)
}

func (c *atRuleCheck) nodes(nodes []Node, around scope) {
	for index := range nodes {
		c.node(&nodes[index], around)
	}
}

func (c *atRuleCheck) node(node *Node, around scope) ordering {
	switch node.Kind {
	case AtRuleNode:
		return c.atRule(node, around)
	case RuleNode:
		if !around.rules {
			c.report(node, ErrMisplacedRule)
		}

		c.nodes(node.Children, around.ruleBlock())

		return orderOrdinary
	case DeclarationNode:
		if !around.declarations && !c.isVariable(node) {
			c.report(node, ErrMisplacedDeclaration)
		}
	case CommentNode:
	}

	return unordered
}

func (c *atRuleCheck) atRule(node *Node, around scope) ordering {
	name := c.document.Source[node.Name.Start+len("@") : node.Name.End]
	rule := c.atRules(name)

	misplaced := c.misplaced(node, &rule, around)
	if misplaced {
		c.report(node, ErrMisplacedAtRule)
	}

	blockError := blockError(node, &rule)
	if blockError != "" {
		c.report(node, blockError)
	}

	c.nodes(node.Children, around.atRuleBlock(name, &rule))

	if misplaced || blockError != "" {
		return unordered
	}

	if node.Block == nil && rule.statementOrder != unordered {
		return rule.statementOrder
	}

	return rule.order
}

func (c *atRuleCheck) isVariable(node *Node) bool {
	name := c.document.Source[node.Name.Start:node.Name.End]

	return c.variables && (strings.HasPrefix(name, "$") || strings.Contains(name, ".$"))
}

func blockError(node *Node, rule *atRule) ErrorCode {
	if rule.block == blockRequired && node.Block == nil {
		return ErrMissingBlock
	}

	if rule.block == blockForbidden && node.Block != nil {
		return ErrUnexpectedBlock
	}

	return ""
}

func (c *atRuleCheck) misplaced(node *Node, rule *atRule, around scope) bool {
	if !around.admits(rule) {
		return true
	}

	switch rule.placement {
	case placedOutsideStyleRules:
		return around.inStyleRule
	case placedAtTopLevel:
		return !around.topLevel
	case placedFirst:
		return node.Start != c.document.Tokens[0].Start
	case placedAnywhere:
	}

	return false
}

func (s scope) admits(rule *atRule) bool {
	if rule.within != nil {
		return namesInclude(rule.within, s.parent)
	}

	return s.atRules || rule.inDeclarations && s.declarations
}

func (s scope) atRuleBlock(name string, rule *atRule) scope {
	inner := scope{parent: name, inStyleRule: s.inStyleRule}

	switch rule.contents {
	case contentsInherited:
		inner.declarations, inner.rules, inner.atRules = s.declarations, s.rules,
			s.atRules
		inner.ruleContents = s.ruleContents

		return inner
	case contentsDeclarations:
		inner.declarations = true
	case contentsRules:
		inner.rules = true
	case contentsMixed:
		inner.declarations, inner.rules, inner.atRules = true, true, true
	}

	inner.ruleContents = rule.ruleContents

	return inner
}

func (s scope) ruleBlock() scope {
	inner := scope{inStyleRule: true}

	switch s.ruleContents {
	case contentsDeclarations:
		inner.declarations = true
	case contentsRules:
		inner.rules = true
	case contentsMixed, contentsInherited:
		inner.declarations, inner.rules, inner.atRules = true, true, true
	}

	return inner
}

func (c *atRuleCheck) report(node *Node, code ErrorCode) {
	c.errors = append(c.errors, Error{Span: node.Span, Code: code})
}
