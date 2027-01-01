package skilllibrary

import (
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/localized"
)

// Errors of a skill activation, matched with errors.Is.
var (
	ErrNoActivationName = localized.NewSentinel(clitext.StateFaultNoSkillName, "a skill activation names the skill it activates")
	ErrCondition        = localized.NewSentinel(clitext.StateFaultSkillCondition, "a skill condition is a relative path inside the session directory, with optional glob wildcards")
)

// Activation puts one skill of the library in a set. A non-empty Condition is a clean relative path, possibly with glob wildcards, that must match something in the session directory for the skill to be active there.
type Activation struct {
	Name      string `json:"name"`
	Condition string `json:"condition,omitempty"`
}

// NewActivation returns the activation of the skill called name, its condition parsed once: an empty when means no condition, otherwise a relative slash path that stays inside the session directory.
func NewActivation(name, when string) (Activation, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return Activation{}, ErrNoActivationName
	}
	condition := strings.TrimSpace(when)
	if condition == "" {
		return Activation{Name: name}, nil
	}
	clean := path.Clean(condition)
	if !fs.ValidPath(clean) || clean == "." || strings.ContainsRune(clean, 0) {
		return Activation{}, fmt.Errorf("%q: %w", when, ErrCondition)
	}
	if _, err := path.Match(clean, ""); err != nil {
		return Activation{}, fmt.Errorf("%q: %w", when, ErrCondition)
	}
	return Activation{Name: name, Condition: clean}, nil
}

// Reason says why a skill of the library is or is not active for one session.
type Reason uint8

// Reason says why a library skill is offered, or hidden, in a session.
const (
	ReasonActive Reason = iota + 1
	ReasonNotActivated
	ReasonConditionUnmet
	ReasonUnreadable
	ReasonNotVisible
	ReasonConditionUnknown
)

// Standing is the state of one skill of the library for one session: active with its current version, or the reason it is not. Cause is the error behind an unknown condition or an unreadable record, and nil otherwise.
type Standing struct {
	Name    string
	Reason  Reason
	Current Version
	Cause   error
}

// Reasons lists every reason a library skill can have in a session.
func Reasons() []Reason {
	return []Reason{ReasonActive, ReasonNotActivated, ReasonConditionUnmet, ReasonUnreadable, ReasonNotVisible, ReasonConditionUnknown}
}

// Standings returns the standing of every skill of the library for a session whose skill directory is dir, sorted by name. A skill whose owner the visible func does not admit is ReasonNotVisible, whatever its activation: activating a skill does not share it. A nil visible admits no owner. A skill whose condition cannot be checked is ReasonConditionUnknown, and its error is joined into the returned error. A skill whose record cannot be read is listed as ReasonUnreadable and its error is joined into the returned error; the readable standings are returned with it, so a broken record never hides the others. A library that cannot be listed returns no standings at all, so the caller keeps the set it already has.
func Standings(lib *Library, uses []Activation, dir string, visible func(Owner) bool) ([]Standing, error) {
	standings, errs, err := readStandings(lib, uses, dir, visible)
	if err != nil {
		return nil, err
	}
	return standings, errors.Join(errs...)
}

// ReadStandings is Standings for a reader that only shows the state: the errors behind an unknown condition or an unreadable record stay in the Cause of their standing, and only a library that cannot be listed is returned as an error.
func ReadStandings(lib *Library, uses []Activation, dir string, visible func(Owner) bool) ([]Standing, error) {
	standings, _, err := readStandings(lib, uses, dir, visible)
	return standings, err
}

func readStandings(lib *Library, uses []Activation, dir string, visible func(Owner) bool) ([]Standing, []error, error) {
	listed, listErr := lib.scan()
	if listErr != nil {
		return nil, nil, listErr
	}
	conditions := conditionsByName(uses)
	probe := newConditionProbe(dir)
	standings := make([]Standing, 0, len(listed.skills)+len(listed.failures))
	var errs []error
	for _, skill := range listed.skills {
		standing, err := standingOf(skill, conditions, probe, visible)
		if err != nil {
			errs = append(errs, err)
		}
		standings = append(standings, standing)
	}
	for _, failure := range listed.failures {
		standings = append(standings, Standing{Name: failure.name, Reason: ReasonUnreadable, Cause: failure.err})
		errs = append(errs, failure.err)
	}
	errs = append(errs, probe.close())
	slices.SortFunc(standings, func(first, second Standing) int {
		return cmp.Compare(first.Name, second.Name)
	})
	return standings, errs, nil
}

// Hidden returns the names of the skills that must not load in a session: the skills that some set cites, the names in cited, whose standing is not active. A skill whose condition cannot be checked is not hidden, since its copies stay in place too. A name no set cites masks nothing, so a local copy of it keeps loading.
func Hidden(standings []Standing, cited map[string]bool) map[string]bool {
	hidden := make(map[string]bool, len(standings))
	for index := range standings {
		settled := standings[index].Reason != ReasonActive && standings[index].Reason != ReasonConditionUnknown
		if settled && cited[standings[index].Name] {
			hidden[standings[index].Name] = true
		}
	}
	return hidden
}

func conditionsByName(uses []Activation) map[string]string {
	byName := make(map[string]string, len(uses))
	for _, use := range uses {
		byName[use.Name] = use.Condition
	}
	return byName
}

func standingOf(skill Skill, conditions map[string]string, probe *conditionProbe, visible func(Owner) bool) (Standing, error) {
	condition, activated := conditions[skill.Name()]
	standing := Standing{Name: skill.Name(), Reason: ReasonNotActivated}
	if !activated {
		return standing, nil
	}
	if visible == nil || !visible(skill.Owner()) {
		standing.Reason = ReasonNotVisible
		return standing, nil
	}
	if condition == "" {
		return withActive(standing, skill), nil
	}
	met, err := probe.matches(condition)
	switch {
	case err != nil:
		standing.Reason = ReasonConditionUnknown
		standing.Cause = err
		return standing, fmt.Errorf("condition of skill %s: %w", skill.Name(), err)
	case !met:
		standing.Reason = ReasonConditionUnmet
		return standing, nil
	}
	return withActive(standing, skill), nil
}

func withActive(standing Standing, skill Skill) Standing {
	standing.Reason = ReasonActive
	standing.Current = skill.Current()
	return standing
}
