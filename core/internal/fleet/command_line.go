package fleet

import (
	"strings"
	"unicode"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/localized"
)

// ErrCommandQuote reports a start command with a quote or a backslash left open at its end.
var ErrCommandQuote = localized.NewSentinel(clitext.HostFaultStartCommandQuote, "--start-command has an unclosed quote or a backslash at its end")

// SplitCommand reads a command line into argv: words separated by blanks, single or double quotes that keep blanks inside a word, and a backslash that escapes the next character. No shell runs it.
func SplitCommand(text string) ([]string, error) {
	var argv []string
	var word strings.Builder
	var quote rune
	escaped, inWord := false, false
	for _, char := range text {
		switch {
		case escaped:
			word.WriteRune(char)
			escaped = false
		case char == '\\' && quote != '\'':
			escaped, inWord = true, true
		case quote != 0:
			if char == quote {
				quote = 0
			} else {
				word.WriteRune(char)
			}
		case char == '"' || char == '\'':
			quote, inWord = char, true
		case unicode.IsSpace(char):
			if inWord {
				argv = append(argv, word.String())
				word.Reset()
				inWord = false
			}
		default:
			word.WriteRune(char)
			inWord = true
		}
	}
	if quote != 0 || escaped {
		return nil, ErrCommandQuote
	}
	if inWord {
		argv = append(argv, word.String())
	}
	return argv, nil
}
