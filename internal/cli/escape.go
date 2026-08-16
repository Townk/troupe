// escape.go inlines the roff and zsh escaping primitives troupe's man.go and
// zsh.go need. They are transcribed verbatim (behavior and doc comments
// unchanged, only receiver package renamed) from ai-playbook's
// internal/climeta/{man,zsh}.go — that package's escaping helpers are the
// single implementation ai-playbook's own docgen relies on, and troupe has no
// dependency on ai-playbook, so the five public helpers (EscapeInline,
// EscapeLine, ZshEscapeBracket, ZshSingleQuote, ZshDescribeEntry) plus their
// private ZshEscapeDescribe dependency are copied here rather than imported.
// See github.com/Townk/ai-playbook internal/climeta/man.go and
// internal/climeta/zsh.go for the source of truth this was copied from.
package cli

import "strings"

// EscapeInline escapes roff special characters for use within a single
// line of running text: backslash becomes the roff escape \e, and every
// hyphen-minus becomes \- (the man-pages(7)-recommended literal-hyphen
// escape, distinguishing it from a hyphenation point). It must run before
// any leading-dot/quote check (EscapeLine) since it never introduces a new
// leading dot or apostrophe.
func EscapeInline(s string) string {
	s = strings.ReplaceAll(s, `\`, `\e`)
	s = strings.ReplaceAll(s, "-", `\-`)
	return s
}

// EscapeLine escapes s (via EscapeInline) and, if the result begins with a
// dot or an apostrophe — which roff would otherwise parse as a
// request/macro invocation — prefixes it with the zero-width \& escape so
// it renders as literal text.
func EscapeLine(s string) string {
	s = EscapeInline(s)
	if strings.HasPrefix(s, ".") || strings.HasPrefix(s, "'") {
		s = `\&` + s
	}
	return s
}

// ZshEscapeBracket escapes s for use inside a zsh _arguments bracket spec
// ('--name[DESC]...'): backslash is doubled first (so the escapes below
// aren't themselves re-escaped), then '[', ']' and ':' are backslash-escaped
// so they can't prematurely close the bracket or be misread as an
// option/message/action field separator.
func ZshEscapeBracket(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `[`, `\[`)
	s = strings.ReplaceAll(s, `]`, `\]`)
	s = strings.ReplaceAll(s, `:`, `\:`)
	return s
}

// ZshEscapeDescribe escapes s for use as the description half of a
// _describe "value:description" array entry: backslash is doubled first,
// then ':' is backslash-escaped so an embedded colon isn't parsed as an
// additional field separator.
func ZshEscapeDescribe(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `:`, `\:`)
	return s
}

// ZshSingleQuote wraps s in single quotes for embedding in the generated
// script, escaping any embedded single quote using the standard shell
// technique: close the quoted string, emit a backslash-escaped literal
// quote, then reopen the quoted string. It must run last — after any
// bracket/describe-field escaping — since those never touch single quotes
// themselves.
func ZshSingleQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// ZshDescribeEntry renders one _describe array entry for name/desc.
func ZshDescribeEntry(name, desc string) string {
	return ZshSingleQuote(name + ":" + ZshEscapeDescribe(desc))
}
