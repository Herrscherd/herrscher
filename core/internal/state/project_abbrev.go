package state

import (
	"errors"
	"fmt"
	"regexp"
	"time"
)

// ErrAbbrevInvalid reports an abbreviation that is not one to three uppercase ASCII letters.
var ErrAbbrevInvalid = errors.New("the project abbreviation must be one to three uppercase letters")

// ProjectActionAbbrev is the journal action of a project abbreviation set or cleared.
const ProjectActionAbbrev = "abbrev"

var abbrevPattern = regexp.MustCompile(`^[A-Z]{1,3}$`)

// ParseAbbrev reads a project abbreviation: one to three uppercase ASCII letters.
func ParseAbbrev(text string) (string, error) {
	if !abbrevPattern.MatchString(text) {
		return "", fmt.Errorf("%w: %q", ErrAbbrevInvalid, text)
	}
	return text, nil
}

// SetProjectAbbrev sets the abbreviation of project on behalf of actor, who must administer it. The empty abbreviation clears it.
func (s *State) SetProjectAbbrev(project, abbrev string, actor Actor, now time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if abbrev != "" {
		if _, err := ParseAbbrev(abbrev); err != nil {
			return err
		}
	}
	return s.changeProjectLocked(project, actor, func(target *Project) error {
		target.Abbrev = abbrev
		recordProjectChange(target, now, actor.Label(), ProjectActionAbbrev, abbrev, "")
		return nil
	})
}
