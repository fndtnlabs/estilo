package estilo_test

import (
	"slices"
	"testing"

	"github.com/fndtnlabs/estilo"
)

func dialects() map[string]func() *estilo.Dialect {
	return map[string]func() *estilo.Dialect{
		"css":      estilo.CSS,
		"custom":   custom,
		"tailwind": estilo.Tailwind,
		"zero": func() *estilo.Dialect {
			return &estilo.Dialect{}
		},
	}
}

func custom() *estilo.Dialect {
	dialect := estilo.CSS()
	dialect.TopLevelSemicolons = true
	dialect.LineComments = true
	dialect.Interpolation = true
	dialect.Variables = true
	dialect.URLFunctions = true
	dialect.TrailingEscapes = true
	dialect.Flags = []string{"important", "default", "global"}
	dialect.NestedProperties = true
	dialect.PropertyHacks = true

	return dialect
}

func TestLineCommentsKeepTheValueOfAWildcardProperty(t *testing.T) {
	t.Parallel()

	dialect := estilo.Tailwind()
	dialect.LineComments = true

	document := estilo.Parse("@theme {\n  --color-*: a // b;\n  --x: c;\n}", dialect)

	var names []string

	for node := range document.All() {
		if node.Kind == estilo.DeclarationNode {
			names = append(names, document.Text(node.Name))
		}
	}

	if want := []string{"--color-*", "--x"}; !slices.Equal(names, want) {
		t.Errorf("declarations %q, want %q", names, want)
	}
}
