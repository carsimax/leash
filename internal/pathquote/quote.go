// Package pathquote renders dynamic values inside text that a person or an
// agent may copy into a shell.
package pathquote

import "strings"

// Quote wraps path in double quotes and escapes only embedded double quotes.
// Every other byte is kept as is, so the original path stays a substring of
// the result (fmt's %q would double backslashes and break that). It is a
// display quoting, not a shell-safe one: use ShellWord for untrusted values.
func Quote(path string) string {
	quotes := strings.Count(path, `"`)
	if quotes == 0 {
		return `"` + path + `"`
	}
	var b strings.Builder
	b.Grow(len(path) + quotes + 2)
	b.WriteByte('"')
	writeEscaped(&b, path, '"', `\"`)
	b.WriteByte('"')
	return b.String()
}

// ShellWord renders value as exactly one POSIX shell word. A non-empty value
// made only of allowlisted ASCII bytes is returned unchanged; anything else
// is single-quoted, with each embedded single quote spliced in as the four
// bytes quote, backslash, quote, quote.
func ShellWord(value string) string {
	if isBareWord(value) {
		return value
	}
	// Each single quote grows from one byte to four.
	const splice = `'\''`
	var b strings.Builder
	b.Grow(len(value) + 2 + strings.Count(value, "'")*(len(splice)-1))
	b.WriteByte('\'')
	writeEscaped(&b, value, '\'', splice)
	b.WriteByte('\'')
	return b.String()
}

// writeEscaped copies s into b, writing replacement in place of every
// occurrence of the byte special.
func writeEscaped(b *strings.Builder, s string, special byte, replacement string) {
	for {
		i := strings.IndexByte(s, special)
		if i < 0 {
			b.WriteString(s)
			return
		}
		b.WriteString(s[:i])
		b.WriteString(replacement)
		s = s[i+1:]
	}
}

// isBareWord reports whether value can be written in a shell without quotes.
// The scan is per byte: every byte of a non-ASCII rune is >= 0x80 and is
// therefore outside the allowlist.
func isBareWord(value string) bool {
	if value == "" {
		return false
	}
	for i := 0; i < len(value); i++ {
		switch c := value[i]; {
		case 'a' <= c && c <= 'z', 'A' <= c && c <= 'Z', '0' <= c && c <= '9':
		case c == '-', c == '_', c == '=', c == '.', c == '/', c == ':', c == ',', c == '+', c == '@':
		default:
			return false
		}
	}
	return true
}
