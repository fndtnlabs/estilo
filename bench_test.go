package estilo_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/fndtnlabs/estilo"
)

func benchmarkPaths(tb testing.TB) []string {
	tb.Helper()

	return testdataPaths(tb, "bench/*")
}

func TestBenchmarkSourcesParse(t *testing.T) {
	t.Parallel()

	for _, path := range benchmarkPaths(t) {
		document := estilo.Parse(readTestdata(t, path), presetOf(path)())
		checkDocument(t, document)

		if len(document.Errors) > 0 {
			t.Errorf("%s has errors: %v", path, document.Errors)
		}
	}
}

func BenchmarkParse(b *testing.B) {
	for _, path := range benchmarkPaths(b) {
		source := readTestdata(b, path)
		dialect := presetOf(path)()

		b.Run(filepath.Base(path), func(b *testing.B) {
			b.SetBytes(int64(len(source)))
			b.ReportAllocs()

			for b.Loop() {
				estilo.Parse(source, dialect)
			}
		})
	}
}

func presetOf(path string) func() *estilo.Dialect {
	switch {
	case strings.HasSuffix(path, ".tailwind.css"):
		return estilo.Tailwind
	case filepath.Ext(path) == ".scss":
		return estilo.SCSS
	default:
		return estilo.CSS
	}
}
