package bridge

import (
	"context"
	"log/slog"

	"github.com/Herrscherd/herrscher-contracts/memory"
)

// SkillEngine discloses the skills of one session: a menu on every turn, then the body of each skill the model asked for.
type SkillEngine interface {
	LimitMenu(tokens int)
	LimitExpansions(tokens int)
	SetHidden(hidden map[string]bool)
	Refresh()
	MenuFloor(more func(hidden int, dirs []string) string) int
	Menu(message string, more func(hidden int, dirs []string) string) string
	Expansions(cut func(name, path string) string) string
	Detect(reply string) []string
	Strip(reply string) string
}

// Skills is what a session is offered. The zero value offers no skill. Open returns the engine over the skills of dir, of the extra roots of the configuration and of the projected library: the bridge calls it once, on the first turn that needs it. Hidden and Projection are read on every turn. ProjectLearned writes the skills the orchestrator learned where Open finds them, once per session, and returns the name of each one it offers, mapped to its key.
type Skills struct {
	Open           func(dir string, extra []string, projected string) SkillEngine
	Hidden         HiddenReader
	Projection     Projection
	ProjectLearned func(ctx context.Context, log *slog.Logger, orch memory.Orchestrator, dir string) map[string]string
}

func (s Skills) projectLearned(ctx context.Context, log *slog.Logger, orch memory.Orchestrator, dir string) map[string]string {
	if s.ProjectLearned == nil {
		return nil
	}
	return s.ProjectLearned(ctx, log, orch, dir)
}

// HiddenReader returns the skills a session must not offer. The bridge calls it on every turn, so an activation changed from the CLI applies from the next turn on. A nil map with an error means the state could not be read and the set in force stays; a map with an error means the set applies and the problem is reported.
type HiddenReader func() (map[string]bool, error)

// Projection is the directory a session's skill library is projected into and the sync that brings it up to date. The bridge runs Sync on every turn before it resolves the skills. An empty Dir or a nil Sync projects nothing.
type Projection struct {
	Dir      string
	Sync     func() (ProjectionReport, error)
	Openings SkillOpeningSink
}

// ProjectionReport is what a sync left in place or moved: the copies a person changed by hand, the modified copies set aside because their skill is no longer active for the session, and the active skills the session's person cannot see, which are not projected. Provided gives the version of each skill whose copy is left in place, which holds even when the sync failed.
type ProjectionReport struct {
	Diverged []string
	SetAside []string
	Unseen   []string
	Provided map[string]int
}
