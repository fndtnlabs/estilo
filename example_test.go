package estilo_test

import (
	"fmt"
	"strings"

	"github.com/fndtnlabs/estilo"
)

func Example() {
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
	// Output:
	// rule "" ".card"
	// declaration "color" "red"
	// rule "" "&:hover"
	// declaration "color" "blue"
	// at-rule "@import" "\"theme.css\""
	// misplaced-at-rule "@import \"theme.css\";"
}

func ExampleParse_css() {
	document := estilo.Parse(`@layer base;
@import "theme.css";
.card { color: red !important; $size: 1px }`, estilo.CSS())

	for _, found := range document.Errors {
		fmt.Printf("%s at %d: %s\n", found.Code, found.Start, document.Text(found.Span))
	}
	// Output:
	// invalid-rule at 65: $size: 1px
}

func ExampleParse_scss() {
	document := estilo.Parse(`$size: 1px !default; // the thinnest line
@mixin line($color) { border: $size solid $color; }`, estilo.SCSS())

	for node := range document.All() {
		fmt.Printf("%s %q %q\n", node.Kind, document.Text(node.Name), document.PreludeText(node))
	}
	// Output:
	// declaration "$size" "1px"
	// comment "" ""
	// at-rule "@mixin" "line($color)"
	// declaration "border" "$size solid $color"
}

func ExampleParse_tailwind() {
	document := estilo.Parse(`@theme { --color-*: initial; --color-accent: red }
@theme { color: red }`, estilo.Tailwind())

	for node := range document.All() {
		if node.Kind == estilo.DeclarationNode {
			fmt.Printf("%s: %s\n", document.Text(node.Name), document.PreludeText(node))
		}
	}

	for _, found := range document.Errors {
		fmt.Printf("%s at %d: %s\n", found.Code, found.Start, document.Text(found.Span))
	}
	// Output:
	// --color-*: initial
	// --color-accent: red
	// color: red
	// misplaced-declaration at 60: color: red
}

func ExampleDocument_Calls() {
	host := `<template><p class="title">Hi</p></template>
<style>
.title { color: v-bind(color); width: calc(1px + v-bind('size.width')); }
</style>`
	within := estilo.Span{
		Start: strings.Index(host, "<style>") + len("<style>"),
		End:   strings.Index(host, "</style>"),
	}
	document := estilo.ParseWithin(host, within, estilo.CSS())

	for node := range document.All() {
		if node.Kind != estilo.DeclarationNode {
			continue
		}

		for call := range document.Calls(node.Prelude) {
			if document.Text(call.Name) != "v-bind" {
				continue
			}

			fmt.Printf(
				"%s at byte %d of the host\n",
				document.Text(call.Arguments),
				call.Arguments.Start,
			)
		}
	}
	// Output:
	// color at byte 76 of the host
	// size.width at byte 110 of the host
}

func ExampleDocument_Classes() {
	host := `<template><p :class="$style.title">Hi</p></template>
<style module>
.title { color: red }
:global(.dark) .title.\31 st { color: white }
</style>`
	within := estilo.Span{
		Start: strings.Index(host, "<style module>") + len("<style module>"),
		End:   strings.Index(host, "</style>"),
	}
	document := estilo.ParseWithin(host, within, estilo.CSS())

	for name := range document.Classes("global") {
		fmt.Printf("%s at byte %d of the host\n", estilo.Unescape(document.Text(name)), name.Start)
	}
	// Output:
	// title at byte 69 of the host
	// title at byte 106 of the host
	// 1st at byte 112 of the host
}

func ExampleDocument_Normalized() {
	document := estilo.Parse(`:root {
  --font: "Inter",  /* default */ sans-serif;
  font-family: "Inter",  /* default */
    sans-serif;
}`, estilo.CSS())

	for node := range document.All() {
		if node.Kind != estilo.DeclarationNode {
			continue
		}

		fmt.Printf("%s: %s\n", document.Text(node.Name), document.Normalized(node.Span))
		fmt.Printf("%s value: %s\n", document.Text(node.Name), document.PreludeText(node))
	}
	// Output:
	// --font: --font: "Inter", sans-serif;
	// --font value: "Inter",  /* default */ sans-serif
	// font-family: font-family: "Inter", sans-serif;
	// font-family value: "Inter", sans-serif
}
