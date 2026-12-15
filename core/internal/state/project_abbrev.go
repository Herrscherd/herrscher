package state

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
)

// ErrAbbrevInvalid reports an abbreviation that is not one to three ASCII letters.
var ErrAbbrevInvalid = errors.New("the project abbreviation must be one to three ASCII letters")

// ProjectActionAbbrev is the journal action of a project abbreviation set or cleared.
const ProjectActionAbbrev = "abbrev"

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

// SetProjectAbbrev sets the abbreviation of project on behalf of actor, who must administer it. The zero Abbrev clears it.
func (s *State) SetProjectAbbrev(project string, abbrev Abbrev, actor Actor, now time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.changeProjectLocked(project, actor, func(target *Project) error {
		target.Abbrev = abbrev
		recordProjectChange(target, now, actor.Label(), ProjectActionAbbrev, abbrev.String(), "")
		return nil
	})
}
