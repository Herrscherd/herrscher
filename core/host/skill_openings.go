package host

import (
	"context"
	"path"
	"path/filepath"
	"time"

	"github.com/Herrscherd/herrscher/core/declaration"
	"github.com/Herrscherd/herrscher/core/internal/skilllibrary"
	"github.com/Herrscherd/herrscher/core/internal/skillopening"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const skillOpeningsDir = "openings"

func skillOpeningStore(statePath string) skillopening.Store {
	return skillopening.Store{Dir: filepath.Join(usageDir(filepath.Dir(statePath)), skillOpeningsDir), Now: time.Now}
}

// SkillOpeningsOf is the sink where the bridge of the session named session records the skills it opens. Each opening gets the session and the project the state gives it.
func SkillOpeningsOf(statePath, session string) skillopening.Sink {
	return sessionOpenings{store: skillOpeningStore(statePath), statePath: statePath, session: session}
}

type sessionOpenings struct {
	store     skillopening.Store
	statePath string
	session   string
}

func (s sessionOpenings) Record(ctx context.Context, openings []skillopening.Opening) error {
	live, err := state.ReadState(s.statePath)
	if err != nil {
		return err
	}
	found, _ := live.FindSession(s.session)
	for index := range openings {
		openings[index].Session = s.session
		openings[index].Project = found.Project
	}
	return s.store.Record(ctx, openings)
}

// SkillOpeningsReader reads the skill openings written at since or later, up to now, with the names of the day files it could not read.
func SkillOpeningsReader(statePath string) func(since, now time.Time) ([]skillopening.Opening, []string, error) {
	store := skillOpeningStore(statePath)
	return store.Openings
}

func providedSkills(standings []skilllibrary.Standing, diverged []string) map[string]int {
	copies := make(map[string]bool, len(diverged))
	for _, key := range diverged {
		copies[key] = true
	}
	provided := make(map[string]int)
	for index := range standings {
		if standings[index].Reason != skilllibrary.ReasonActive || divergedInAnyDir(copies, standings[index].Name) {
			continue
		}
		provided[standings[index].Name] = standings[index].Current.Number
	}
	return provided
}

func divergedInAnyDir(copies map[string]bool, name string) bool {
	for _, dir := range declaration.SkillsDirs() {
		if copies[path.Join(dir, name)] {
			return true
		}
	}
	return false
}
