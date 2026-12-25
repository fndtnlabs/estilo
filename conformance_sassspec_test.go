package estilo_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/fndtnlabs/estilo"
)

type sassSpec struct {
	Spec    string `json:"spec"`
	Input   string `json:"input"`
	Message string `json:"message"`
}

func readSassSpecs(tb testing.TB, path string, count int) []sassSpec {
	tb.Helper()

	specs := []sassSpec{}

	for line := range strings.Lines(readTestdata(tb, path)) {
		var spec sassSpec

		err := json.Unmarshal([]byte(line), &spec)
		if err != nil {
			tb.Fatal(path, err)
		}

		specs = append(specs, spec)
	}

	if len(specs) != count {
		tb.Fatalf("read %d specs of %s, want %d", len(specs), path, count)
	}

	return specs
}

func TestConformanceSassSpec(t *testing.T) {
	t.Parallel()

	for _, spec := range readSassSpecs(t, "conformance/sassspec/accept.jsonl", 12441) {
		t.Run("accept/"+spec.Spec, func(t *testing.T) {
			t.Parallel()

			document := estilo.Parse(spec.Input, estilo.SCSS())
			checkDocument(t, document)

			if len(document.Errors) > 0 {
				t.Errorf(
					"%d errors, the first %s %s",
					len(document.Errors),
					document.Errors[0].Code,
					quoted(spec.Input, document.Errors[0].Span),
				)
			}
		})
	}

	for _, spec := range readSassSpecs(t, "conformance/sassspec/reject.jsonl", 399) {
		t.Run("reject/"+spec.Spec, func(t *testing.T) {
			t.Parallel()

			document := estilo.Parse(spec.Input, estilo.SCSS())
			checkDocument(t, document)

			if len(document.Errors) == 0 {
				t.Errorf("no error; Dart Sass reports %q", spec.Message)
			}
		})
	}
}
