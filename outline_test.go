package estilo_test

import (
	"fmt"
	"strings"

	"github.com/fndtnlabs/estilo"
)

func outline(document *estilo.Document) string {
	var result strings.Builder

	writeNodes(&result, document.Source, document.Roots, 0)

	return result.String()
}

func writeNodes(result *strings.Builder, source string, nodes []estilo.Node, depth int) {
	for index := range nodes {
		writeNode(result, source, &nodes[index], depth)
	}
}

func writeNode(result *strings.Builder, source string, node *estilo.Node, depth int) {
	fmt.Fprintf(result, "%s%s %s", strings.Repeat("  ", depth), node.Kind, spanOf(node.Span))

	if node.Name.Start != node.Name.End {
		fmt.Fprintf(result, " name %s %s", spanOf(node.Name), quoted(source, node.Name))
	}

	if len(node.Prelude) > 0 {
		prelude := estilo.Span{
			Start: node.Prelude[0].Start,
			End:   node.Prelude[len(node.Prelude)-1].End,
		}
		fmt.Fprintf(result, " prelude %s", quoted(source, prelude))
	}

	for _, valueFlag := range node.Flags {
		fmt.Fprintf(result, " flag %s %s", spanOf(valueFlag), quoted(source, valueFlag))
	}

	if node.Block != nil {
		fmt.Fprintf(result, " block %s", spanOf(*node.Block))
	}

	result.WriteString("\n")
	writeNodes(result, source, node.Children, depth+1)
}

func quoted(source string, span estilo.Span) string {
	if span.Start < 0 || span.End > len(source) || span.Start > span.End {
		return "out-of-range"
	}

	return fmt.Sprintf("%q", source[span.Start:span.End])
}
