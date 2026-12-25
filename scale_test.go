package estilo_test

import (
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/fndtnlabs/estilo"
)

const (
	linearGrowth   = 16
	linearSlack    = 4
	linearAttempts = 10
)

//nolint:paralleltest // timings need the machine to themselves
func TestParseTimeGrowsLinearly(t *testing.T) {
	tests := []struct {
		name    string
		dialect func() *estilo.Dialect
		size    int
		source  func(size int) string
	}{
		{"url interpolations", estilo.SCSS, 1000, func(size int) string {
			return "a{b:" + strings.Repeat("url(#{", size)
		}},
		{"nested url interpolations", estilo.SCSS, 500, func(size int) string {
			return "a{b:" + strings.Repeat("url(#{", size) + "a" +
				strings.Repeat(" b)}", size) + "}"
		}},
		{"misplaced theme declarations", estilo.Tailwind, 2500, func(size int) string {
			return "@theme{" + strings.Repeat("a:b;", size) + "}"
		}},
		{"function declarations", estilo.SCSS, 2500, func(size int) string {
			return "@function f(){" + strings.Repeat("a:b;", size) + "}"
		}},
		{"invalid expressions", estilo.SCSS, 2500, func(size int) string {
			return strings.Repeat("a{b:) 1 +}", size)
		}},
		{"strings in interpolations", estilo.SCSS, 60, func(size int) string {
			return "a{b:" + strings.Repeat(`"#{`, size) + strings.Repeat("x ", size*50) +
				strings.Repeat(`}"`, size) + "}"
		}},
		{"unclosed if", estilo.SCSS, 2000, func(size int) string {
			return "a{b:" + strings.Repeat("if(", size)
		}},
		{"sass in if", estilo.SCSS, 300, func(size int) string {
			return "a{b:" + strings.Repeat("if(sass(", size) + "1 + " + strings.Repeat("))", size) +
				"}"
		}},
		{"named arguments", estilo.SCSS, 1000, func(size int) string {
			return "a{b:f(" + numberedNames("$a", ": 1, ", size) + ")}"
		}},
		{"parameters", estilo.SCSS, 1000, func(size int) string {
			return "@mixin f(" + numberedNames("$a", ", ", size) + "){}"
		}},
		{"configured variables", estilo.SCSS, 1000, func(size int) string {
			return `@use "a" with (` + numberedNames("$a", ": 1, ", size) + ");"
		}},
		{"nested supports conditions", estilo.SCSS, 20, func(size int) string {
			return "@supports " + strings.Repeat("(#{a} and ", size) + "(" +
				strings.Repeat("x ", size*50) + ")" + strings.Repeat(")", size) + "{}"
		}},
		{"values after blocks", estilo.CSS, 60, func(size int) string {
			return strings.Repeat("a:{", size) + strings.Repeat("x ", size*50) +
				strings.Repeat("} x", size)
		}},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			small, large := test.source(test.size), test.source(test.size*linearGrowth)

			for range linearAttempts {
				limit := parseTime(small, test.dialect(), linearGrowth) * linearSlack
				if parseTime(large, test.dialect(), 1) <= limit {
					return
				}
			}

			t.Errorf("%d times the input takes more than %d times as long",
				linearGrowth, linearGrowth*linearSlack)
		})
	}
}

func numberedNames(prefix, separator string, size int) string {
	var builder strings.Builder

	for index := range size {
		builder.WriteString(prefix + strconv.Itoa(index) + separator)
	}

	return builder.String()
}

func parseTime(source string, dialect *estilo.Dialect, times int) time.Duration {
	start := time.Now()

	for range times {
		estilo.Parse(source, dialect)
	}

	return time.Since(start)
}
