package estilo_test

import (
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
		{"url interpolations", custom, 1000, func(size int) string {
			return "a{b:" + strings.Repeat("url(#{", size)
		}},
		{"nested url interpolations", custom, 500, func(size int) string {
			return "a{b:" + strings.Repeat("url(#{", size) + "a" +
				strings.Repeat(" b)}", size) + "}"
		}},
		{"misplaced theme declarations", estilo.Tailwind, 2500, func(size int) string {
			return "@theme{" + strings.Repeat("a:b;", size) + "}"
		}},
		{"strings in interpolations", custom, 60, func(size int) string {
			return "a{b:" + strings.Repeat(`"#{`, size) + strings.Repeat("x ", size*50) +
				strings.Repeat(`}"`, size) + "}"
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

func parseTime(source string, dialect *estilo.Dialect, times int) time.Duration {
	start := time.Now()

	for range times {
		estilo.Parse(source, dialect)
	}

	return time.Since(start)
}
