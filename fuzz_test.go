package estilo_test

import (
	"bufio"
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/fndtnlabs/estilo"
)

func FuzzParse(f *testing.F) {
	for _, source := range fuzzSeeds(f) {
		f.Add(source)
	}

	f.Fuzz(func(t *testing.T, source string) {
		for name, dialect := range dialects() {
			for _, within := range []estilo.Span{{End: len(source)}, fuzzWindow(source)} {
				checkParse(t, source, within, dialect())

				if t.Failed() {
					t.Fatalf("the window %v fails in dialect %s", within, name)
				}
			}
		}
	})
}

func checkParse(t *testing.T, source string, within estilo.Span, dialect *estilo.Dialect) {
	t.Helper()

	document := estilo.ParseWithin(source, within, dialect)
	checkDocument(t, document)

	if !reflect.DeepEqual(estilo.ParseWithin(source, within, dialect), document) {
		t.Error("a second parse gives another document")
	}
}

func fuzzSeeds(tb testing.TB) []string {
	tb.Helper()

	seeds := []string{}
	for _, path := range goldenPaths(tb) {
		seeds = append(seeds, readGolden(tb, path).input(tb))
	}

	seeds = append(seeds, tokenizerInputs(tb)...)

	return append(seeds, parsingInputs(tb)...)
}

func fuzzWindow(source string) estilo.Span {
	if source == "" {
		return estilo.Span{Start: 1, End: -1}
	}

	return estilo.Span{
		Start: int(source[0]) % (len(source) + 1),
		End:   len(source) + 1 - int(source[len(source)-1])%(len(source)+2),
	}
}

func tokenizerInputs(tb testing.TB) []string {
	tb.Helper()

	inputs := []string{}
	lines := bufio.NewScanner(strings.NewReader(readTestdata(tb,
		"conformance/csstokenizer/cases.jsonl")))
	lines.Buffer(nil, 1<<20)

	for lines.Scan() {
		var found struct {
			Input string `json:"input"`
		}

		err := json.Unmarshal(lines.Bytes(), &found)
		if err != nil {
			tb.Fatal(err)
		}

		inputs = append(inputs, found.Input)
	}

	err := lines.Err()
	if err != nil {
		tb.Fatal(err)
	}

	return inputs
}

func parsingInputs(tb testing.TB) []string {
	tb.Helper()

	inputs := []string{}

	for _, path := range testdataPaths(tb, "conformance/cssparsing/*.json") {
		var pairs []json.RawMessage

		err := json.Unmarshal([]byte(readTestdata(tb, path)), &pairs)
		if err != nil {
			tb.Fatal(path, err)
		}

		for index := 0; index < len(pairs); index += 2 {
			var input string

			err = json.Unmarshal(pairs[index], &input)
			if err != nil {
				tb.Fatal(path, err)
			}

			inputs = append(inputs, input)
		}
	}

	return inputs
}
