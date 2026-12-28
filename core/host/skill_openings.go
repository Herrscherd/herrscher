package host

import (
	"context"
	"path/filepath"
	"time"

	"github.com/Herrscherd/herrscher/core/bridge"
	"github.com/Herrscherd/herrscher/core/internal/skillopening"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/statedir"
)

const skillOpeningsDir = "openings"

func skillOpeningStore(statePath string) skillopening.Store {
	return skillopening.Store{Dir: filepath.Join(statedir.Usage(statePath), skillOpeningsDir), Now: time.Now}
}

// SkillOpeningsOf is the sink where the bridge of the session named session records the skills it opens. Each opening gets the session and the project the state gives it.
func SkillOpeningsOf(statePath, session string) bridge.SkillOpeningSink {
	return sessionOpenings{store: skillOpeningStore(statePath), statePath: statePath, session: session}
}

type sessionOpenings struct {
	store     skillopening.Store
	statePath string
	session   string
}

func (s sessionOpenings) Record(ctx context.Context, opened []bridge.SkillOpening) error {
	live, err := state.ReadState(s.statePath)
	if err != nil {
		return err
	}
	found, _ := live.FindSession(s.session)
	openings := make([]skillopening.Opening, 0, len(opened))
	for _, opening := range opened {
		openings = append(openings, skillopening.Opening{
			Time:    opening.Time,
			Skill:   opening.Skill,
			Version: opening.Version,
			Agent:   opening.Agent,
			Session: s.session,
			Project: found.Project,
			Turn:    opening.Turn,
		})
	}
	return s.store.Record(ctx, openings)
}

// SkillOpeningsReader reads the skill openings written at since or later, up to now, with the names of the day files it could not read.
func SkillOpeningsReader(statePath string) func(since, now time.Time) ([]skillopening.Opening, []string, error) {
	store := skillOpeningStore(statePath)
	return store.Openings
}
