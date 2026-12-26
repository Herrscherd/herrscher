package host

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
	"github.com/Herrscherd/herrscher/core/internal/skilllibrary"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const (
	skillProjectionDir     = "skill-projection"
	skillProjectionDirPerm = fs.FileMode(0o700)
)

func skillProjectionBase(statePath string) string {
	return filepath.Join(filepath.Dir(statePath), skillProjectionDir)
}

func skillProjectionRoot(statePath, session string) (string, error) {
	if err := skilllibrary.CheckProjectionSession(session); err != nil {
		return "", err
	}
	return filepath.Join(skillProjectionBase(statePath), session), nil
}

// EnsureSkillProjectionRoot creates the directory the skills of the session named session are projected into, with the skill directories the backends declare in it, and returns it. When it cannot, it logs the cause and returns the empty string, so the backend starts without a library root.
func EnsureSkillProjectionRoot(log *slog.Logger, statePath, session string) string {
	root, err := skillProjectionRoot(statePath, session)
	if err == nil {
		err = makeSkillProjectionRoot(root)
	}
	if err != nil {
		log.Warn("skill projection root unavailable; the session starts without the skill library", "session", session, "err", err)
		return ""
	}
	return root
}

func makeSkillProjectionRoot(root string) error {
	if err := os.MkdirAll(root, skillProjectionDirPerm); err != nil {
		return err
	}
	for _, dir := range declaration.SkillsDirs() {
		if err := os.MkdirAll(filepath.Join(root, dir), skillProjectionDirPerm); err != nil {
			return err
		}
	}
	return nil
}

// SkillProjectionOf is the projection of the session named session, whose skills are the ones it may use in dir.
func SkillProjectionOf(ctx context.Context, statePath, dir, session string) bridge.Projection {
	projection := bridge.Projection{Sync: SkillProjectionSync(ctx, statePath, dir, session), Openings: SkillOpeningsOf(statePath, session)}
	if root, err := skillProjectionRoot(statePath, session); err == nil {
		projection.Dir = root
	}
	return projection
}

type standingsReader func(lib *skilllibrary.Library, uses []skilllibrary.Activation, dir string, visible func(skilllibrary.Owner) bool) ([]skilllibrary.Standing, error)

func sessionStandings(read standingsReader, statePath, dir, session string, live *state.State) ([]skilllibrary.Standing, error) {
	found, _ := live.FindSession(session)
	actor, actorErr := actorOfPrincipal(live, authz.SessionPrincipal(session))
	circles := skillCircles{store: live}
	standings, err := read(skilllibrary.Open(skillLibraryRoot(statePath), nil), live.SkillActivationsFor(found.Agent, found.Parent), dir, func(owner skilllibrary.Owner) bool {
		return actor.Linked() && circles.Reads(actor, owner)
	})
	return standings, errors.Join(actorErr, err)
}

// SkillProjectionSync returns the sync that brings the projection of the session named session up to date with the skills it may use in dir. It reports the copies a person changed by hand, the copies it set aside because their skill is no longer active for the session, the active skills the session's person cannot see, and the versions of the copies left in place; when the state cannot be read, it returns an error and leaves the copies in force as they are.
func SkillProjectionSync(ctx context.Context, statePath, dir, session string) func() (bridge.ProjectionReport, error) {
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
		lib := skilllibrary.Open(skillLibraryRoot(statePath), nil)
		report, projectErr := lib.Project(ctx, skilllibrary.Projection{Base: skillProjectionBase(statePath), Session: session, Incarnation: incarnation, Dirs: declaration.SkillsDirs(), Live: sessionLiveAs(statePath, session, incarnation)}, standings)
		return bridge.ProjectionReport{Diverged: report.Diverged, SetAside: report.SetAside, Unseen: unseenSkills(standings), Provided: providedSkills(report.Placed, report.Diverged)}, errors.Join(listErr, projectErr)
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
	standings, err := sessionStandings(skilllibrary.ReadStandings, statePath, seedRunDir(found), session, live)
	if err != nil {
		return skilllibrary.SessionSkills{}, true, err
	}
	edits, fault := projectionEdits(skillProjectionBase(statePath), session)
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
