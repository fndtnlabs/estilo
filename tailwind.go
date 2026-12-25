package estilo

import (
	"bytes"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	keyframesName = "@keyframes"
	utilityText   = `(?:[a-zA-Z_-]|[0-9]+(?:\.[0-9]+)*)*`
)

var (
	staticUtility = regexp.MustCompile(
		`^-?[a-z]` + utilityText + `(?:/` + utilityText + `)?(?:[0-9][.%])?$`,
	)
	functionalUtility = regexp.MustCompile(`^-?[a-z][a-zA-Z0-9_-]*-\*$`)
	variantName       = regexp.MustCompile(`^@?[a-z0-9](?:[a-zA-Z0-9_-]*[a-zA-Z0-9])?$`)
)

// Tailwind returns a new dialect of Tailwind CSS 4.3.5, which reads declarations at the top level
// and checks the Tailwind at-rules.
func Tailwind() *Dialect {
	return &Dialect{
		TopLevelDeclarations: true,
		TopLevelSemicolons:   true,
		WildcardProperties:   true,
		rules: presetRules{
			atRules: tailwindAtRules(CSS().rules.atRules),
			grammar: checkTailwind,
		},
	}
}

func tailwindAtRules(css func(name string) atRule) func(name string) atRule {
	return func(name string) atRule {
		switch name {
		case importName, "reference":
			return atRule{}
		case "utility":
			return atRule{block: blockRequired, placement: placedAtTopLevel}
		case "custom-variant", "source", "config":
			return atRule{placement: placedAtTopLevel}
		case "plugin":
			return atRule{contents: contentsDeclarations, placement: placedAtTopLevel}
		case "apply":
			return atRule{inDeclarations: true}
		case "keyframes":
			keyframes := css(name)
			keyframes.placement = placedAnywhere

			return keyframes
		default:
			return css(name)
		}
	}
}

type tailwindChecker struct {
	document *Document
	errors   []Error
}

type tailwindContext struct {
	parent      string
	topLevel    bool
	inStyleRule bool
	inKeyframes bool
}

func checkTailwind(document *Document) []Error {
	check := &tailwindChecker{document: document}
	check.nodes(document.Roots, tailwindContext{topLevel: true})

	return check.errors
}

func (c *tailwindChecker) nodes(nodes []Node, around tailwindContext) {
	for index := range nodes {
		c.node(&nodes[index], around)
	}
}

func (c *tailwindChecker) node(node *Node, around tailwindContext) {
	switch node.Kind {
	case RuleNode:
		c.nodes(
			node.Children,
			tailwindContext{inStyleRule: true, inKeyframes: around.inKeyframes},
		)
	case AtRuleNode:
		c.atRule(node, around)
	case DeclarationNode, CommentNode:
	}
}

func (c *tailwindChecker) atRule(node *Node, around tailwindContext) {
	name := c.name(node)

	if around.topLevel && c.isCustomVariant(node, name) {
		c.customVariant(node)

		return
	}

	c.checkAtRule(node, name, around)

	c.nodes(node.Children, tailwindContext{
		parent:      name,
		inStyleRule: around.inStyleRule,
		inKeyframes: around.inKeyframes || name == keyframesName,
	})
}

func (c *tailwindChecker) checkAtRule(node *Node, name string, around tailwindContext) {
	switch name {
	case "@utility":
		c.utility(node, around)
	case "@theme":
		c.theme(node)
	case "@source":
		c.sourceOrConfig(node)
		c.source(node, around)
	case "@config":
		c.sourceOrConfig(node)
	case "@plugin":
		c.plugin(node, around)
	case "@apply":
		c.apply(node, around)
	case keyframesName:
		c.keyframes(node, around)
	default:
	}
}

func (c *tailwindChecker) isCustomVariant(node *Node, name string) bool {
	switch name {
	case "@custom-variant":
		return true
	case "@variant":
		return !hasContents(node) || c.holdsSlot(node.Children)
	default:
		return false
	}
}

func (c *tailwindChecker) customVariant(node *Node) {
	name, selector := c.customVariantParts(node)
	body := hasContents(node)

	if !variantName.MatchString(name) {
		c.report(node, ErrInvalidPrelude)
	}

	if body && selector {
		c.report(node, ErrUnexpectedBlock)
	}

	if !body && !selector {
		c.report(node, ErrMissingBlock)
	}
}

func (c *tailwindChecker) holdsSlot(nodes []Node) bool {
	for index := range nodes {
		node := &nodes[index]
		if node.Kind == AtRuleNode && c.name(node) == "@slot" {
			return true
		}

		if c.holdsSlot(node.Children) {
			return true
		}
	}

	return false
}

func (c *tailwindChecker) theme(node *Node) {
	for index := range node.Children {
		child := &node.Children[index]

		switch child.Kind {
		case DeclarationNode:
			if !strings.HasPrefix(c.name(child), "--") {
				c.report(child, ErrMisplacedDeclaration)
			}
		case RuleNode:
			c.report(child, ErrMisplacedRule)
		case AtRuleNode:
			if c.name(child) != keyframesName {
				c.report(child, ErrMisplacedAtRule)
			}
		case CommentNode:
		}
	}
}

func (c *tailwindChecker) sourceOrConfig(node *Node) {
	if hasContents(node) {
		c.report(node, ErrUnexpectedBlock)
	}
}

func (c *tailwindChecker) source(node *Node, around tailwindContext) {
	path := strings.TrimPrefix(c.params(node, true), "not ")

	if inline, ok := strings.CutPrefix(path, "inline("); ok {
		path = strings.TrimFunc(inline[:max(len(inline), 1)-1], isJSWhitespace)
	}

	if around.topLevel && !isQuoted(path) {
		c.report(node, ErrInvalidPrelude)
	}
}

func isQuoted(path string) bool {
	return path != "" && (path[0] == '"' || path[0] == '\'') && path[len(path)-1] == path[0]
}

func (c *tailwindChecker) plugin(node *Node, around tailwindContext) {
	if around.topLevel && utf8.RuneCountInString(c.params(node, true)) <= len(`""`) {
		c.report(node, ErrInvalidPrelude)
	}
}

func (c *tailwindChecker) utility(node *Node, around tailwindContext) {
	if !around.topLevel {
		return
	}

	if node.Block != nil && !hasContents(node) {
		c.report(node, ErrMissingBlock)
	}

	if !isUtilityName(Unescape(c.params(node, true))) {
		c.report(node, ErrInvalidPrelude)
	}
}

func isUtilityName(name string) bool {
	return functionalUtility.MatchString(name) || staticUtility.MatchString(name) &&
		!strings.HasSuffix(name, "/") &&
		(!strings.HasSuffix(name, "-") || strings.ContainsAny(name, "./"))
}

func (c *tailwindChecker) keyframes(node *Node, around tailwindContext) {
	if around.inStyleRule && around.parent != "@theme" {
		c.report(node, ErrMisplacedAtRule)
	}
}

func (c *tailwindChecker) apply(node *Node, around tailwindContext) {
	if around.inKeyframes || around.parent == "@plugin" {
		c.report(node, ErrMisplacedAtRule)

		return
	}

	custom, utilities := false, false

	for part := range strings.FieldsFuncSeq(c.params(node, false), isJSWhitespace) {
		if strings.HasPrefix(part, "--") {
			custom = true

			continue
		}

		utilities = true
	}

	if custom == utilities {
		c.report(node, ErrInvalidRule)

		return
	}

	if utilities && hasContents(node) {
		c.report(node, ErrUnexpectedBlock)
	}
}

func (c *tailwindChecker) customVariantParts(node *Node) (string, bool) {
	params := c.params(node, true)

	separator := topLevelSpace(params)
	if separator < 0 {
		return params, false
	}

	selector := params[separator+1:]

	return params[:separator], selector != "" && selector[0] != ' '
}

func topLevelSpace(params string) int {
	closers := []byte{}

	for index := 0; index < len(params); index++ {
		character := params[index]
		if len(closers) == 0 && character == ' ' {
			return index
		}

		switch character {
		case '\\':
			index++
		case '"', '\'':
			index = closingQuote(params, index)
		case '(', '[', '{':
			closers = append(closers, closingBracket(character))
		case ')', ']', '}':
			closers, _ = bytes.CutSuffix(closers, []byte{character})
		default:
		}
	}

	return -1
}

func closingQuote(text string, open int) int {
	index := open + 1
	for ; index < len(text); index++ {
		if text[index] == '\\' {
			index++

			continue
		}

		if text[index] == text[open] {
			return index
		}
	}

	return index
}

func closingBracket(opener byte) byte {
	switch opener {
	case '(':
		return ')'
	case '[':
		return ']'
	default:
		return '}'
	}
}

func (c *tailwindChecker) params(node *Node, collapse bool) string {
	var params strings.Builder

	for _, token := range node.Prelude {
		text := c.document.Source[token.Start:token.End]

		switch {
		case token.Kind == CommentToken:
		case token.Kind == WhitespaceToken && collapse:
			collapseWhitespace(&params, text, c.document.Source[token.End:])
		default:
			params.WriteString(text)
		}
	}

	return strings.TrimSpace(params.String())
}

func collapseWhitespace(params *strings.Builder, text, after string) {
	for index := range len(text) {
		next := after
		if index+1 < len(text) {
			next = text[index+1:]
		}

		character := text[index]
		if isCollapsible(character) && startsWithCollapsible(next) {
			continue
		}

		if character == '\n' {
			writeLineBreak(params)

			continue
		}

		params.WriteByte(character)
	}
}

func writeLineBreak(params *strings.Builder) {
	written := params.String()
	if written != "" && !isCollapsible(written[len(written)-1]) {
		params.WriteByte(' ')
	}
}

func startsWithCollapsible(text string) bool {
	return text != "" && isCollapsible(text[0]) || strings.HasPrefix(text, "\r\n")
}

func isCollapsible(character byte) bool {
	return character == ' ' || character == '\t' || character == '\n'
}

func hasContents(node *Node) bool {
	for index := range node.Children {
		if node.Children[index].Kind != CommentNode {
			return true
		}
	}

	return false
}

func (c *tailwindChecker) name(node *Node) string {
	return c.document.Source[node.Name.Start:node.Name.End]
}

func isJSWhitespace(character rune) bool {
	return character == byteOrderMark || character != '\u0085' && unicode.IsSpace(character)
}

func (c *tailwindChecker) report(node *Node, code ErrorCode) {
	c.errors = append(c.errors, Error{Span: node.Span, Code: code})
}
