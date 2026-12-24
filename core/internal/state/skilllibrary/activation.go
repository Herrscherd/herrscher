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
)

// Standing is the state of one skill of the library for one session: active with its current version, or the reason it is not.
type Standing struct {
	Name    string
	Reason  Reason
	Current Version
}

// Standings returns the standing of every skill of the library for a session whose skill directory is dir, sorted by name. A skill whose record cannot be read is listed as ReasonUnreadable and its error is joined into the returned error; the readable standings are returned with it, so a broken record never hides the others.
func Standings(lib *Library, uses []state.SkillActivation, dir string) ([]Standing, error) {
	skills, listErr := lib.List()
	conditions := conditionsByName(uses)
	probe := newConditionProbe(dir)
	standings := make([]Standing, 0, len(skills))
	var probeErrs []error
	for _, skill := range skills {
		standing, err := standingOf(skill, conditions, probe)
		if err != nil {
			probeErrs = append(probeErrs, err)
		}
		standings = append(standings, standing)
	}
	probeErrs = append(probeErrs, probe.close())
	for _, name := range corruptNames(listErr) {
		standings = append(standings, Standing{Name: name, Reason: ReasonUnreadable})
	}
	slices.SortFunc(standings, func(first, second Standing) int {
		return cmp.Compare(first.Name, second.Name)
	})
	return standings, errors.Join(listErr, errors.Join(probeErrs...))
}

// Hidden returns the names of the skills that must not load in a session: every skill of the library whose standing is not active.
func Hidden(standings []Standing) map[string]bool {
	hidden := make(map[string]bool, len(standings))
	for _, standing := range standings {
		if standing.Reason != ReasonActive {
			hidden[standing.Name] = true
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

func standingOf(skill Skill, conditions map[string]string, probe *conditionProbe) (Standing, error) {
	condition, activated := conditions[skill.Name()]
	standing := Standing{Name: skill.Name(), Reason: ReasonNotActivated}
	if !activated {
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

func corruptNames(err error) []string {
	var names []string
	var walk func(error)
	walk = func(current error) {
		if current == nil {
			return
		}
		var many interface{ Unwrap() []error }
		if errors.As(current, &many) {
			for _, inner := range many.Unwrap() {
				walk(inner)
			}
			return
		}
		var corrupt *CorruptError
		if errors.As(current, &corrupt) {
			names = append(names, corrupt.Skill)
			return
		}
		walk(errors.Unwrap(current))
	}
	walk(err)
	return names
}
