<div align="center">
  <h1>estilo</h1>
  <p>A strict Go parser for CSS and Tailwind CSS with exact byte offsets.</p>
</div>

**estilo** parses CSS and Tailwind CSS into a tree with exact byte offsets, for tools such as linters and formatters. Each dialect **follows its reference**, read from source: the CSS Syntax Level 3 Editor's Draft and Tailwind CSS 4.3.5. Input the reference rejects reports an error, and input it accepts reports none, except where estilo is deliberately stricter so that a sheet without errors is valid in every dialect. estilo checks syntax only: it does not validate properties, and it has no dependencies outside the standard library.

## Getting Started

Requirements: Go 1.26 or later.

> [!WARNING]
> Under active development. Expect breaking changes between versions — pin an exact version with `go get github.com/fndtnlabs/estilo@<version>`.

```sh
go get github.com/fndtnlabs/estilo@latest
```

## Usage

Parsing never fails: `Parse` returns the tree with a sorted list of errors.

```go
document := estilo.Parse(`.card {
  color: red;
  &:hover { color: blue !important }
}
@import "theme.css";`, estilo.CSS())

for node := range document.All() {
	fmt.Printf("%s %q %q\n", node.Kind, document.Text(node.Name), document.PreludeText(node))
}

for _, found := range document.Errors {
	fmt.Printf("%s %q\n", found.Code, document.Text(found.Span))
}
```

```text
rule "" ".card"
declaration "color" "red"
rule "" "&:hover"
declaration "color" "blue"
at-rule "@import" "\"theme.css\""
misplaced-at-rule "@import \"theme.css\";"
```

`ParseWithin` reads a window of a larger file, such as the body of a `<style>` element, and keeps offsets in that file.

For another syntax, such as `//` comments, `$variables`, `#{…}` interpolation or nested properties, set the fields of a `Dialect` of your own.

## Documentation

The [package documentation](https://pkg.go.dev/github.com/fndtnlabs/estilo) covers windows of a host file, dialects of your own, function calls, class selectors and the error codes. [AGENTS.md](AGENTS.md) describes the code invariants and the commands, and [NOTICE.md](NOTICE.md) lists the conformance suites that CSS is checked against, with their pins and licenses.

## License

[MIT](LICENSE) © Lucas Castro
