package skilllibrary

import (
	"cmp"
	"errors"
	"io/fs"
	"os"
	"slices"

	"github.com/Herrscherd/herrscher/core/internal/state"
)

// Reason says why a skill of the library is or is not active for one session.
type Reason uint8

// Reason says why a library skill is offered, or hidden, in a session.
const (
	ReasonActive Reason = iota + 1
	ReasonNotActivated
	ReasonConditionUnmet
	ReasonUnreadable
	ReasonNotVisible
)

// Standing is the state of one skill of the library for one session: active with its current version, or the reason it is not.
type Standing struct {
	Name    string
	Reason  Reason
	Current Version
}

// Standings returns the standing of every skill of the library for a session whose skill directory is dir, sorted by name. A skill whose owner the visible func does not admit is ReasonNotVisible, whatever its activation: activating a skill does not share it. A nil visible admits no owner. A skill whose record cannot be read is listed as ReasonUnreadable and its error is joined into the returned error; the readable standings are returned with it, so a broken record never hides the others. A library that cannot be listed returns no standings at all, so the caller keeps the set it already has.
func Standings(lib *Library, uses []state.SkillActivation, dir string, visible func(Owner) bool) ([]Standing, error) {
	listed, listErr := lib.scan()
	if listErr != nil {
		return nil, listErr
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
		standings = append(standings, Standing{Name: failure.name, Reason: ReasonUnreadable})
		errs = append(errs, failure.err)
	}
	errs = append(errs, probe.close())
	slices.SortFunc(standings, func(first, second Standing) int {
		return cmp.Compare(first.Name, second.Name)
	})
	return standings, errors.Join(errs...)
}

// Hidden returns the names of the skills that must not load in a session: the skills that some set cites, the names in cited, whose standing is not active. A name no set cites masks nothing, so a local copy of it keeps loading.
func Hidden(standings []Standing, cited map[string]bool) map[string]bool {
	hidden := make(map[string]bool, len(standings))
	for index := range standings {
		if standings[index].Reason != ReasonActive && cited[standings[index].Name] {
			hidden[standings[index].Name] = true
		}
	}
	return hidden
}

func conditionsByName(uses []state.SkillActivation) map[string]string {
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
	if !met {
		standing.Reason = ReasonConditionUnmet
	}
	if !met || err != nil {
		return standing, err
	}
	return withActive(standing, skill), nil
}

func withActive(standing Standing, skill Skill) Standing {
	standing.Reason = ReasonActive
	standing.Current = skill.Current()
	return standing
}

type conditionProbe struct {
	dir  string
	root *os.Root
	open bool
}

func newConditionProbe(dir string) *conditionProbe {
	return &conditionProbe{dir: dir}
}

func (p *conditionProbe) matches(pattern string) (bool, error) {
	if p.dir == "" {
		return false, nil
	}
	if !p.open {
		p.open = true
		root, err := os.OpenRoot(p.dir)
		if errors.Is(err, fs.ErrNotExist) {
			return false, nil
		}
		if err != nil {
			return false, err
		}
		p.root = root
	}
	if p.root == nil {
		return false, nil
	}
	matches, err := fs.Glob(p.root.FS(), pattern)
	return len(matches) > 0, err
}

func (p *conditionProbe) close() error {
	if p.root == nil {
		return nil
	}
	return p.root.Close()
}
