package host

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/Herrscherd/herrscher/core/bridge"
	"github.com/Herrscherd/herrscher/core/declaration"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/state/skilllibrary"
	"github.com/Herrscherd/herrscher/internal/localname"
)

const (
	skillProjectionDir     = "skill-projection"
	skillProjectionDirPerm = fs.FileMode(0o700)
)

func skillProjectionBase(statePath string) string {
	return filepath.Join(filepath.Dir(statePath), skillProjectionDir)
}

// EnsureSkillProjectionRoot creates the directory the skills of the session named session are projected into, next to the state, and returns it; it returns the empty string when the session name names no directory or the directory cannot be made.
func EnsureSkillProjectionRoot(statePath, session string) string {
	if localname.Check(session) != nil {
		return ""
	}
	root := filepath.Join(skillProjectionBase(statePath), session)
	if os.MkdirAll(root, skillProjectionDirPerm) != nil {
		return ""
	}
	return root
}

// SkillProjectionOf is the projection of the session named session, whose skills are the ones it may use in dir.
func SkillProjectionOf(ctx context.Context, statePath, dir, session string) bridge.Projection {
	return bridge.Projection{
		Dir:  EnsureSkillProjectionRoot(statePath, session),
		Sync: SkillProjectionSync(ctx, statePath, dir, session),
	}
}

// sessionStandings returns the standing of every library skill for the session named session, as its agent set, its parent and the person it acts for see them in dir.
func sessionStandings(statePath, dir, session string, live *state.State) ([]skilllibrary.Standing, error) {
	found, _ := live.FindSession(session)
	actor, actorErr := actorOfPrincipal(live, authz.SessionPrincipal(session))
	return skilllibrary.Standings(skilllibrary.Open(skillLibraryRoot(statePath), nil), live.SkillActivationsFor(found.Agent, found.Parent), dir, func(owner skilllibrary.Owner) bool {
		return actorErr == nil && skillVisibleTo(live, actor, owner) == nil
	})
}

// SkillProjectionSync returns the sync that brings the projection of the session named session up to date with the skills it may use in dir, and returns the copies a person changed by hand.
func SkillProjectionSync(ctx context.Context, statePath, dir, session string) func() ([]string, error) {
	return func() ([]string, error) {
		live, err := state.ReadState(statePath)
		if err != nil {
			return nil, err
		}
		standings, listErr := sessionStandings(statePath, dir, session, live)
		if standings == nil {
			return nil, listErr
		}
		lib := skilllibrary.Open(skillLibraryRoot(statePath), nil)
		report, projectErr := lib.Project(ctx, skilllibrary.Projection{Base: skillProjectionBase(statePath), Session: session, Dirs: declaration.SkillsDirs()}, standings)
		return report.Diverged, errors.Join(listErr, projectErr)
	}
}
