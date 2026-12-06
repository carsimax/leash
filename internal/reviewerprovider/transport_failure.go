package reviewerprovider

import (
	"strings"
	"unicode/utf8"
)

// failureExcerptLimit bounds, in bytes, the standard output excerpt quoted
// in a transport failure.
const failureExcerptLimit = 512

// transportFailureDetail picks the text that explains a failed reviewer
// process: standard error as written when it says anything, otherwise a
// bounded single-line excerpt of standard output.
func transportFailureDetail(stderr, stdout []byte) string {
	if strings.TrimSpace(string(stderr)) != "" {
		return string(stderr)
	}
	return firstLineExcerpt(string(stdout))
}

// firstLineExcerpt returns the first line of text, cut to the excerpt limit
// without splitting a character, with whitespace runs collapsed.
func firstLineExcerpt(text string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(text), "\n")
	if len(line) > failureExcerptLimit {
		cut := failureExcerptLimit
		for cut > 0 && !utf8.RuneStart(line[cut]) {
			cut--
		}
		line = line[:cut]
	}
	return strings.Join(strings.Fields(line), " ")
}
