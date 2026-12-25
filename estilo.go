// Package estilo parses CSS, SCSS and Tailwind CSS into tokens and a tree with exact byte
// offsets.
//
// [Parse] never fails: it returns the tree and the syntax errors found. It checks syntax only: it
// does not validate properties, compile Sass or evaluate expressions. A [Dialect] holds what
// differs between languages; [CSS], [SCSS] and [Tailwind] return ready-made ones.
package estilo

import (
	"cmp"
	"slices"
)

// Parse reads source in dialect; a nil dialect is the zero [Dialect].
func Parse(source string, dialect *Dialect) *Document {
	return ParseWithin(source, Span{End: len(source)}, dialect)
}

// ParseWithin is [Parse] for the window within of source, such as the body of a <style> element.
// Offsets stay absolute in source, and a window outside it is clamped to it.
func ParseWithin(source string, within Span, dialect *Dialect) *Document {
	if dialect == nil {
		dialect = &Dialect{}
	}

	within.End = min(max(within.End, 0), len(source))
	within.Start = min(max(within.Start, 0), within.End)

	tokens, errors := tokenize(source, within, dialect)
	document := &Document{
		Source:         source,
		Within:         within,
		Tokens:         tokens,
		rawCustomNames: dialect.rules.rawCustomNames,
	}
	tooDeep := slices.ContainsFunc(errors, func(found Error) bool {
		return found.Code == ErrNestingTooDeep
	})
	errors = append(errors, build(document, dialect, tooDeep)...)
	errors = append(errors, checkAtRules(document, dialect)...)
	sortErrors(errors)
	document.Errors = errors

	if dialect.rules.grammar != nil {
		errors = append(errors, dialect.rules.grammar(document)...)
		sortErrors(errors)
	}

	document.Errors = dropDuplicates(errors)

	return document
}

func sortErrors(errors []Error) {
	slices.SortStableFunc(errors, func(left, right Error) int {
		return cmp.Compare(left.Start, right.Start)
	})
}

func dropDuplicates(errors []Error) []Error {
	kept := errors[:0]
	run := 0

	for _, found := range errors {
		if len(kept) > 0 && kept[len(kept)-1].Start != found.Start {
			run = len(kept)
		}

		if !slices.Contains(kept[run:], found) {
			kept = append(kept, found)
		}
	}

	return kept
}
