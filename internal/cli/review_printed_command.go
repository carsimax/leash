package cli

import "fmt"

// SplitPrintedCommandWords splits a printed command line back into words,
// inverting the shell quoting the review transitions print: single quotes
// are literal, a backslash escapes one rune outside quotes, and blanks end a
// word. Double quotes carry no meaning.
func SplitPrintedCommandWords(line string) ([]string, error) {
	words := []string{}
	var word []rune
	inWord, quoted, escaped := false, false, false
	for _, char := range line {
		switch {
		case quoted:
			if char == '\'' {
				quoted = false
			} else {
				word = append(word, char)
			}
		case escaped:
			word = append(word, char)
			escaped = false
		case char == '\\':
			escaped, inWord = true, true
		case char == '\'':
			quoted, inWord = true, true
		case char == ' ' || char == '\t' || char == '\n' || char == '\r':
			if inWord {
				words = append(words, string(word))
				word, inWord = word[:0], false
			}
		default:
			word = append(word, char)
			inWord = true
		}
	}
	if quoted {
		// refusal:by-design world-action: the printed line itself is malformed; the exit is fixing its emitter
		return nil, fmt.Errorf("printed a command with an unterminated quote: %q", line)
	}
	if escaped {
		// refusal:by-design world-action: the printed line itself is malformed; the exit is fixing its emitter
		return nil, fmt.Errorf("printed a command with a trailing escape: %q", line)
	}
	if inWord {
		words = append(words, string(word))
	}
	return words, nil
}

// ReviewOperationFlagSurface returns the flag names a negotiated review verb
// accepts, without contract and help.
func ReviewOperationFlagSurface(verb string) (map[string]bool, bool) {
	row, ok := reviewIntegrationOperationByCommand(verb)
	if !ok {
		return nil, false
	}
	surface := map[string]bool{}
	for _, group := range [][]string{row.ValueFlags, row.BoolFlags, row.IntFlags} {
		for _, name := range group {
			surface[name] = true
		}
	}
	if len(surface) == 0 {
		return nil, false
	}
	return surface, true
}
