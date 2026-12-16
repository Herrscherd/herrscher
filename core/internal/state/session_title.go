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

// ErrSessionTitle reports a session title that is too long or holds a control character.
var ErrSessionTitle = errors.New("session title is invalid")

// SessionTitle is a checked session title: trimmed, at most [MaxSessionTitleRunes] runes, and free of control characters. Its zero value means no title.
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
	if strings.IndexFunc(text, unicode.IsControl) >= 0 {
		return SessionTitle{}, fmt.Errorf("%w: contains a control character", ErrSessionTitle)
	}
	return SessionTitle{text: text}, nil
}

// String returns the title, or the empty string for the zero title.
func (t SessionTitle) String() string {
	return t.text
}

// SetSessionTitle stores the title of the named session and persists it only when it changes. It reports false when no session has the name.
func (s *State) SetSessionTitle(name string, title SessionTitle) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	idx, ok := s.sessionIndexLocked(name)
	if !ok {
		return false, nil
	}
	if s.Sessions[idx].Title == title.String() {
		return true, nil
	}
	return true, setAndSaveLocked(s, &s.Sessions[idx].Title, title.String())
}
