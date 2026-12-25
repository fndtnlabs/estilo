# estilo

A strict Go parser for CSS, SCSS and Tailwind CSS with exact byte offsets. It only parses: it does not validate properties, compile Sass or evaluate expressions.

## Principles

- **The reference decides.** Input the dialect's reference rejects reports an error; input it accepts reports none. References: CSS Syntax Level 3 Editor's Draft (`w3c/csswg-drafts` `css-syntax-3/Overview.bs`), Dart Sass 1.108.2, Tailwind CSS 4.3.5. Read their source, not memory. Give deliberate strictness its reason in the golden's first lines or in `testdata/conformance/cssparsing/divergences.txt`.
- **One behaviour, one field.** The shared tokenizer, builder and at-rule check vary by dialect only through the fields of `Dialect`, `presetRules` and `atRule`; everything else goes in the dialect's grammar.

## Commands

- Finish only when `task ready` passes.
- Run `GOWORK=off GOTOOLCHAIN=go1.26.0 go test ./...` after using another API of the standard library: `go.mod` targets Go 1.26, and `task ready` runs on the installed Go.
- One golden: `go test -run 'TestGoldens/^<dialect>$/^<name>$' .`, with `-update` to rewrite it.
- `go test -run TestConformanceCSSParsing -update .` rewrites the suite's `divergences.txt`; a new `unexplained` entry fails until you write its reason.
- `task bench`: time and allocations per file.
- Regenerate a suite under `testdata/conformance/` only from the commit and versions `NOTICE.md` pins for it, then read the diff before keeping it:
  - `sassspec`: fetch that sass-spec commit with `git fetch --depth 1 https://github.com/sass/sass-spec.git <commit>` into an empty repository and check out `FETCH_HEAD`; in an empty folder, `bun add --exact` the packages `bun generate.ts` names when run without arguments; then run it with both paths. It needs a bun with `Bun.YAML` (1.4.4 works).
  - `csstokenizer`: extract `npm pack @rmenke/css-tokenizer-tests@<version>` and run `bun generate.ts <extracted>/package`. Keep `LICENSE`, because the package ships none.
  - `cssparsing`: overwrite every file in the folder except `divergences.txt` with `gh api "repos/SimonSapin/css-parsing-tests/contents/<file>?ref=<commit>" -H 'Accept: application/vnd.github.raw'`. Add no other upstream file: the color, An+B and `stylesheet_bytes.json` fixtures test value parsing and byte decoding, and `Parse` takes decoded text and parses no values.

## Architecture

| What | Where |
| --- | --- |
| A difference between dialects | `dialect.go`: a `Dialect` field when a caller may set it, a `presetRules` field when only a preset does, an `atRule` field when it belongs to one at-rule |
| An at-rule's placement or block | the dialect's at-rule table: `cssAtRule` (`css.go`), `scssAtRule` (`scss.go`), `tailwindAtRules` (`tailwind.go`) |
| A check only one dialect makes | that dialect's grammar: `checkCharsets` (`css.go`), `checkSCSS` (`scss_*.go`), `checkTailwind` (`tailwind.go`) |
| A query on a parsed document | a `Document` method in `queries.go` |

## Testing

- A fix starts with a test that fails without it.
- A behaviour change adds a golden under `testdata/<dialect>/`.
- Test through the public API in package `estilo_test`; an `_internal_test.go` file is only for an invariant `Parse` cannot reach, as `tokenizer_internal_test.go` is for the tokenizer's own errors.
- A construct that is read again or searched for ahead gets a case in `scale_test.go`.

## References

- `../GO_ARCHITECTURE.md`: the standard of every fndtn Go repository, kept in the folder that holds them. Read it before writing Go here.
