package projects

import (
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode"

	"github.com/Herrscherd/herrscher/core/internal/authz"
)

const abbrevVowels = "aeiouy"

var abbrevPattern = regexp.MustCompile(`^[A-Za-z]{1,3}$`)

// Abbrev is the short name of a project: one to three ASCII letters, kept in uppercase. The zero value is no abbreviation.
type Abbrev struct {
	text string
}

// ParseAbbrev reads a project abbreviation: one to three ASCII letters, returned in uppercase.
func ParseAbbrev(text string) (Abbrev, error) {
	if !abbrevPattern.MatchString(text) {
		return Abbrev{}, fmt.Errorf("%w: %q", ErrAbbrevInvalid, text)
	}
	return Abbrev{text: strings.ToUpper(text)}, nil
}

// String returns the abbreviation in uppercase, or the empty string when there is none.
func (a Abbrev) String() string {
	return a.text
}

// MarshalText writes the abbreviation as its text, empty when there is none.
func (a Abbrev) MarshalText() ([]byte, error) {
	return []byte(a.text), nil
}

// UnmarshalText reads an abbreviation written by MarshalText, refusing any text ParseAbbrev refuses.
func (a *Abbrev) UnmarshalText(data []byte) error {
	if len(data) == 0 {
		*a = Abbrev{}
		return nil
	}
	parsed, err := ParseAbbrev(string(data))
	if err != nil {
		return err
	}
	*a = parsed
	return nil
}

// SetAbbrev sets the abbreviation of the project. The zero Abbrev clears it.
func (p *Project) SetAbbrev(abbrev Abbrev, actor authz.Actor, now time.Time) {
	p.Abbrev = abbrev
	p.record(now, actor, ActionAbbrev, abbrev.String(), "")
}

// DerivedAbbrev builds the abbreviation shown for a project without one: the initials of its first two words, or for a single word its first letter and the first consonant that follows a vowel.
func DerivedAbbrev(name string) Abbrev {
	words := strings.FieldsFunc(name, isNotASCIILetter)
	switch {
	case len(words) == 0:
		return Abbrev{}
	case len(words) > 1:
		return Abbrev{text: strings.ToUpper(words[0][:1] + words[1][:1])}
	default:
		return Abbrev{text: strings.ToUpper(singleWordAbbrev(strings.ToLower(words[0])))}
	}
}

// ShownAbbrev returns the abbreviation the project was given, or the derived one when none was set.
func (p *Project) ShownAbbrev() Abbrev {
	if p.Abbrev.String() != "" {
		return p.Abbrev
	}
	return DerivedAbbrev(p.Name)
}

func singleWordAbbrev(word string) string {
	for index := 1; index < len(word); index++ {
		if isAbbrevVowel(word[index-1]) && !isAbbrevVowel(word[index]) {
			return word[:1] + word[index:index+1]
		}
	}
	if len(word) > 1 {
		return word[:2]
	}
	return word
}

func isAbbrevVowel(letter byte) bool {
	return strings.IndexByte(abbrevVowels, letter) >= 0
}

func isNotASCIILetter(r rune) bool {
	return r > unicode.MaxASCII || !unicode.IsLetter(r)
}
