package skillview

import (
	"context"
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"

	"github.com/Herrscherd/herrscher/core/bridge"
	"github.com/Herrscherd/herrscher/core/declaration"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/launchcmd"
	"github.com/Herrscherd/herrscher/core/internal/skilllibrary"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/state/accessview"
)

const (
	projectionDir     = "skill-projection"
	projectionDirPerm = fs.FileMode(0o700)
)

// ProjectionBase is the folder that holds the projections of the sessions of the state file at statePath.
func ProjectionBase(statePath string) string {
	return filepath.Join(filepath.Dir(statePath), projectionDir)
}

func projectionRoot(statePath, session string) (string, error) {
	if err := skilllibrary.CheckProjectionSession(session); err != nil {
		return "", err
	}
	return filepath.Join(ProjectionBase(statePath), session), nil
}

// EnsureProjectionRoot creates the directory the skills of the session named session are projected into, with the skill directories the backends declare in it, and returns it. When it cannot, it logs the cause and returns the empty string, so the backend starts without a library root.
func EnsureProjectionRoot(log *slog.Logger, statePath, session string) string {
	root, err := projectionRoot(statePath, session)
	if err == nil {
		err = makeProjectionRoot(root)
	}
	if err != nil {
		log.Warn("skill projection root unavailable; the session starts without the skill library", "session", session, "err", err)
		return ""
	}
	return root
}

func makeProjectionRoot(root string) error {
	if err := os.MkdirAll(root, projectionDirPerm); err != nil {
		return err
	}
	for _, dir := range declaration.SkillsDirs() {
		if err := os.MkdirAll(filepath.Join(root, dir), projectionDirPerm); err != nil {
			return err
		}
	}
	return nil
}

// ProjectionOf is the projection of the session named session, whose skills are the ones it may use in dir.
func ProjectionOf(ctx context.Context, statePath, dir, session string) bridge.Projection {
	projection := bridge.Projection{Sync: ProjectionSync(ctx, statePath, dir, session), Openings: OpeningsOf(statePath, session)}
	if root, err := projectionRoot(statePath, session); err == nil {
		projection.Dir = root
	}
	return projection
}

type standingsReader func(lib *skilllibrary.Library, uses []skilllibrary.Activation, dir string, visible func(skilllibrary.Owner) bool) ([]skilllibrary.Standing, error)

func sessionStandings(read standingsReader, statePath, dir, session string, live *state.State) ([]skilllibrary.Standing, error) {
	found, _ := live.FindSession(session)
	actor, actorErr := accessview.Of(live).Actor(authz.SessionPrincipal(session))
	circles := Circles{store: live}
	standings, err := read(skilllibrary.Open(LibraryRoot(statePath), nil), live.SkillActivationsFor(found.Agent, found.Parent), dir, func(owner skilllibrary.Owner) bool {
		return actor.Linked() && circles.Reads(actor, owner)
	})
	return standings, errors.Join(actorErr, err)
}

// ProjectionSync returns the sync that brings the projection of the session named session up to date with the skills it may use in dir, and leaves the copies as they are when the state cannot be read.
func ProjectionSync(ctx context.Context, statePath, dir, session string) func() (bridge.ProjectionReport, error) {
	return func() (bridge.ProjectionReport, error) {
		live, err := state.ReadState(statePath)
		if err != nil {
			return bridge.ProjectionReport{}, err
		}
		standings, listErr := sessionStandings(skilllibrary.Standings, statePath, dir, session, live)
		if standings == nil {
			return bridge.ProjectionReport{}, listErr
		}
		incarnation := live.SessionIncarnation(session)
		lib := skilllibrary.Open(LibraryRoot(statePath), nil)
		report, projectErr := lib.Project(ctx, skilllibrary.Projection{Base: ProjectionBase(statePath), Session: session, Incarnation: incarnation, Dirs: declaration.SkillsDirs(), Live: sessionLiveAs(statePath, session, incarnation)}, standings)
		return bridge.ProjectionReport{Diverged: report.Diverged, SetAside: report.SetAside, Unseen: unseenSkills(standings), Provided: report.Placed}, errors.Join(listErr, projectErr)
	}
}

func sessionSkillsOf(statePath, session string) (skilllibrary.SessionSkills, bool, error) {
	live, err := state.ReadState(statePath)
	if err != nil {
		return skilllibrary.SessionSkills{}, false, err
	}
	found, known := live.FindSession(session)
	if !known {
		return skilllibrary.SessionSkills{}, false, nil
	}
	standings, err := sessionStandings(skilllibrary.ReadStandings, statePath, launchcmd.RunFolder(found.Dir, found.Worktree), session, live)
	if err != nil {
		return skilllibrary.SessionSkills{}, true, err
	}
	edits, fault := projectionEdits(ProjectionBase(statePath), session)
	return skilllibrary.SessionSkills{Standings: standings, Edits: edits, Fault: fault}, true, nil
}

func projectionEdits(base, session string) ([]skilllibrary.ProjectionEdit, *skilllibrary.RootFault) {
	edits, err := skilllibrary.InspectProjection(base, session)
	if err != nil {
		return nil, &skilllibrary.RootFault{Root: filepath.Join(base, session), Err: err}
	}
	return edits, nil
}

func sessionLive(statePath, session string) func() (bool, error) {
	return func() (bool, error) {
		live, err := state.ReadState(statePath)
		if err != nil {
			return false, err
		}
		return live.SessionNamed(session), nil
	}
}

func sessionLiveAs(statePath, session, incarnation string) func() (bool, error) {
	return func() (bool, error) {
		live, err := state.ReadState(statePath)
		if err != nil {
			return false, err
		}
		return live.SessionNamed(session) && live.SessionIncarnation(session) == incarnation, nil
	}
}

func unseenSkills(standings []skilllibrary.Standing) []string {
	var names []string
	for index := range standings {
		if standings[index].Reason == skilllibrary.ReasonNotVisible {
			names = append(names, standings[index].Name)
		}
	}
	return names
}
