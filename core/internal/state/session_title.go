package state

import (
	"errors"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

// MaxSessionTitleRunes is the longest session title, in runes, once trimmed.
const MaxSessionTitleRunes = 80

// ErrSessionTitle reports a session title that is too long or holds a control, invisible or bidirectional character.
var ErrSessionTitle = errors.New("session title is invalid")

// SessionTitle is a checked session title: trimmed, at most [MaxSessionTitleRunes] runes, and free of control, invisible and bidirectional characters. Its zero value means no title.
type SessionTitle struct {
	text string
}

// ParseSessionTitle checks raw and returns the title it names. Surrounding spaces are removed, and a blank raw is the zero title that clears the session's title.
func ParseSessionTitle(raw string) (SessionTitle, error) {
	text := strings.TrimSpace(raw)
	if text == "" {
		return SessionTitle{}, nil
	}
	if utf8.RuneCountInString(text) > MaxSessionTitleRunes {
		return SessionTitle{}, fmt.Errorf("%w: longer than %d characters", ErrSessionTitle, MaxSessionTitleRunes)
	}
	if strings.ContainsFunc(text, hiddenOrControl) {
		return SessionTitle{}, fmt.Errorf("%w: contains a control, invisible or bidirectional character", ErrSessionTitle)
	}
	return SessionTitle{text: text}, nil
}

func hiddenOrControl(char rune) bool {
	return unicode.IsControl(char) || unicode.In(char, unicode.Cf, unicode.Zl, unicode.Zp)
}

// String returns the title, or the empty string for the zero title.
func (t SessionTitle) String() string {
	return t.text
}
