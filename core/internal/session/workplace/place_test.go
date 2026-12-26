package workplace_test

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/session/workplace"
)

func textOf(t *testing.T, lang i18n.Language, key clitext.Key, params clitext.Params) string {
	t.Helper()
	text, err := clitext.NewMessages().Text(lang, key, params)
	if err != nil {
		t.Fatal(err)
	}
	return text
}

func TestAFailedCloneSaysWhyInTheLanguageOfTheReader(t *testing.T) {
	refusedByTheForge := errors.New("auth required")
	for _, tc := range []struct {
		name   string
		cause  error
		key    clitext.Key
		params clitext.Params
	}{
		{name: "invalid repository", cause: workplace.ErrRepositorySpec, key: clitext.HostErrRepoSpec},
		{name: "forge not connected", cause: contracts.ErrForgeNotConnected, key: clitext.HostErrForgeNotConnected, params: clitext.Params{clitext.ParamForge: testForge}},
		{name: "clone failed", cause: refusedByTheForge, key: clitext.HostErrCloneFailed, params: clitext.Params{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			world := newWorld()
			world.cloneErr = fmt.Errorf("clone owner/repo: %w", tc.cause)
			_, err := world.desk().Place(t.Context(), workplace.Wanted{Session: "demo", Clone: "owner/repo"})
			if !errors.Is(err, tc.cause) {
				t.Fatalf("Place = %v, want the cause %v kept", err, tc.cause)
			}
			for _, lang := range []i18n.Language{i18n.English, i18n.French} {
				got, translated := clitext.NewMessages().ErrorText(lang, err)
				if want := textOf(t, lang, tc.key, tc.params); !translated || !strings.HasPrefix(got, want) {
					t.Fatalf("refusal in %s = %q, want it to open with %q", lang, got, want)
				}
			}
			if len(world.steps) != 0 {
				t.Fatalf("the refused clone still did %v", world.steps)
			}
		})
	}
}

func TestACloneIsRefusedOnAnotherHost(t *testing.T) {
	world := newWorld()
	_, err := world.desk().Place(t.Context(), workplace.Wanted{Session: "demo", Host: "box", Clone: "owner/repo"})
	if !errors.Is(err, workplace.ErrCloneUnsupported) {
		t.Fatalf("Place = %v, want ErrCloneUnsupported", err)
	}
	if want := textOf(t, i18n.English, clitext.HostErrCloneUnsupported, clitext.Params{clitext.ParamHost: "box"}); err.Error() != want {
		t.Fatalf("refusal = %q, want %q", err, want)
	}
}

func TestAClonedRepositoryBecomesTheProjectOfTheSession(t *testing.T) {
	world := newWorld()
	placed, err := world.desk().Place(t.Context(), workplace.Wanted{Session: "demo", Project: "other", Clone: "owner/cloned"})
	if err != nil {
		t.Fatal(err)
	}
	if placed.Project != "cloned" || placed.Directory != "/ws/cloned" || placed.RunsIn() != "/wt/demo" {
		t.Fatalf("placed = %+v, want the working copy of the cloned project", placed)
	}
}

func TestAWordThatCannotNameAProjectIsRefused(t *testing.T) {
	world := newWorld()
	_, err := world.desk().Place(t.Context(), workplace.Wanted{Session: "demo", Project: "not a project"})
	if unnamed, found := errors.AsType[*workplace.ProjectNameError](err); !found || unnamed.Name != "not a project" {
		t.Fatalf("Place = %v, want the project name refused", err)
	}
}

func TestARepositoryAskedWithoutItsProjectIsRefused(t *testing.T) {
	world := newWorld()
	_, err := world.desk().Place(t.Context(), workplace.Wanted{Session: "demo", Repository: "alpha"})
	if alone, found := errors.AsType[*workplace.RepositoryAloneError](err); !found || alone.Repository != "alpha" {
		t.Fatalf("Place = %v, want the repository refused without its project", err)
	}
}

func TestASharedAgentIsRefusedBeforeAnythingIsDone(t *testing.T) {
	world := newWorld()
	_, err := world.desk().Place(t.Context(), workplace.Wanted{Session: "demo", Clone: "owner/repo", Agent: "nova", Shared: true})
	if shared, ok := errors.AsType[*workplace.SharedAgentError](err); !ok || shared.Agent != "nova" {
		t.Fatalf("Place = %v, want the shared agent refused", err)
	}
	if len(world.steps) != 0 {
		t.Fatalf("the refused session still did %v", world.steps)
	}
}

func TestASharedSessionWorksInTheRepositoryItself(t *testing.T) {
	world := newWorld()
	desk := world.desk()
	placed, err := desk.Place(t.Context(), workplace.Wanted{Session: "demo", Project: "app", Shared: true})
	if err != nil {
		t.Fatal(err)
	}
	if placed.Folder != "" || placed.RunsIn() != "/ws/app" {
		t.Fatalf("placed = %+v, want the repository itself", placed)
	}
	if err := desk.Undo(t.Context(), placed); err != nil {
		t.Fatal(err)
	}
	if want := []string{"ensure app in /ws/app"}; !slices.Equal(world.steps, want) {
		t.Fatalf("steps = %v, want %v", world.steps, want)
	}
}

func TestANewWorkingCopyStartsWhereTheProjectSays(t *testing.T) {
	for _, tc := range []struct {
		name    string
		present bool
		wanted  workplace.Wanted
		want    string
	}{
		{name: "new on this machine", wanted: workplace.Wanted{Project: "app"}, want: "origin/main"},
		{name: "a base was asked for", wanted: workplace.Wanted{Project: "app", Base: "v1"}, want: "v1"},
		{name: "on another host", wanted: workplace.Wanted{Project: "app", Host: "box"}},
		{name: "already there", present: true, wanted: workplace.Wanted{Project: "app"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			world := newWorld()
			world.base, world.present = "origin/main", tc.present
			tc.wanted.Session = "demo"
			placed, err := world.desk().Place(t.Context(), tc.wanted)
			if err != nil {
				t.Fatal(err)
			}
			if world.asked.Base != tc.want || placed.Asked != tc.want {
				t.Fatalf("copy asked from %q, recorded %q, want %q", world.asked.Base, placed.Asked, tc.want)
			}
		})
	}
}

func TestAnAgentOutsideAnyRepositoryGetsAScratchFolder(t *testing.T) {
	world := newWorld()
	world.copyPath = ""
	placed, err := world.desk().Place(t.Context(), workplace.Wanted{Session: "demo", Project: "app", Agent: "nova"})
	if err != nil {
		t.Fatal(err)
	}
	if !placed.Scratch || placed.Folder != "/ws/app/scratch/demo" {
		t.Fatalf("placed = %+v, want a scratch folder", placed)
	}
	placed.Release()
	if world.holding != 0 {
		t.Fatalf("%d reservation(s) left after the release", world.holding)
	}
}

func TestARefusedPlacementKeepsNoReservation(t *testing.T) {
	refused := errors.New("no space left")
	for name, prepare := range map[string]func(*world){
		"the copy fails":              func(w *world) { w.copyErr = refused },
		"the scratch of agents fails": func(w *world) { w.copyPath, w.scratchErr = "", refused },
	} {
		t.Run(name, func(t *testing.T) {
			world := newWorld()
			prepare(world)
			if _, err := world.desk().Place(t.Context(), workplace.Wanted{Session: "demo", Project: "app", Agent: "nova"}); !errors.Is(err, refused) {
				t.Fatalf("Place = %v, want %v", err, refused)
			}
			if world.holding != 0 {
				t.Fatalf("%d reservation(s) left after the refusal", world.holding)
			}
		})
	}
}

func TestAFolderHeldElsewhereIsRefused(t *testing.T) {
	for name, prepare := range map[string]func(*world){
		"another session records it": func(w *world) { w.holder = &workplace.Holder{Session: "beta"} },
		"another process holds it":   func(w *world) { w.reserveErr = workplace.ErrReserved },
	} {
		t.Run(name, func(t *testing.T) {
			world := newWorld()
			prepare(world)
			_, err := world.desk().Place(t.Context(), workplace.Wanted{Session: "demo", Project: "app"})
			if !errors.Is(err, workplace.ErrTaken) || !strings.Contains(err.Error(), "/ws/app/copies/demo") {
				t.Fatalf("Place = %v, want ErrTaken naming the folder", err)
			}
		})
	}
}

func TestABranchThatExistsIsNamedInTheRefusal(t *testing.T) {
	world := newWorld()
	world.copyErr = fmt.Errorf("git: %w", workplace.ErrBranchExists)
	_, err := world.desk().Place(t.Context(), workplace.Wanted{Session: "demo", Project: "app", Branch: "feature/r"})
	want := textOf(t, i18n.English, clitext.WorktreeBranchExists, clitext.Params{clitext.ParamBranch: `"feature/r"`})
	if !errors.Is(err, workplace.ErrBranchExists) || err.Error() != want {
		t.Fatalf("Place = %v, want %q", err, want)
	}
}

func placedWith(t *testing.T, world *world) (*workplace.Desk, workplace.Placed) {
	t.Helper()
	desk := world.desk()
	placed, err := desk.Place(t.Context(), workplace.Wanted{Session: "demo", Project: "app"})
	if err != nil {
		t.Fatal(err)
	}
	world.steps = nil
	return desk, placed
}

func TestUndoDropsTheCreatedBranchAfterTheCopyIsRemoved(t *testing.T) {
	world := newWorld()
	world.created = workplace.Branch{Name: "feature/r", Start: "abc123"}
	desk, placed := placedWith(t, world)
	if err := desk.Undo(t.Context(), placed); err != nil {
		t.Fatalf("undo: %v", err)
	}
	if want := []string{"remove by force /wt/demo", "drop feature/r at abc123"}; !slices.Equal(world.steps, want) {
		t.Fatalf("steps = %v, want %v", world.steps, want)
	}
}

func TestUndoKeepsTheBranchWhenTheCopyStaysOnDisk(t *testing.T) {
	world := newWorld()
	world.created = workplace.Branch{Name: "feature/r", Start: "abc123"}
	world.removeErr = errors.New("busy")
	desk, placed := placedWith(t, world)
	err := desk.Undo(t.Context(), placed)
	if len(world.steps) != 0 {
		t.Fatalf("steps = %v, want the branch kept while its copy is still on disk", world.steps)
	}
	if !errors.Is(err, world.removeErr) || !strings.Contains(err.Error(), "feature/r") {
		t.Fatalf("undo = %v, want the kept branch named", err)
	}
}

func TestUndoSurfacesABranchThatCouldNotBeDeleted(t *testing.T) {
	world := newWorld()
	world.created = workplace.Branch{Name: "feature/r", Start: "abc123"}
	world.dropErr = errors.New("locked")
	desk, placed := placedWith(t, world)
	if err := desk.Undo(t.Context(), placed); !errors.Is(err, world.dropErr) {
		t.Fatalf("undo = %v, want the branch deletion failure", err)
	}
}

func TestUndoKeepsAFolderThatWasThereBefore(t *testing.T) {
	for _, project := range []string{"app", ""} {
		world := newWorld()
		world.present = true
		desk := world.desk()
		placed, err := desk.Place(t.Context(), workplace.Wanted{Session: "demo", Project: project})
		if err != nil {
			t.Fatal(err)
		}
		world.steps = nil
		if err := desk.Undo(t.Context(), placed); err != nil || len(world.steps) != 0 {
			t.Fatalf("project %q: undo = %v after %v, want the folder kept", project, err, world.steps)
		}
	}
}

func TestUndoRemovesANewScratchFolder(t *testing.T) {
	world := newWorld()
	desk := world.desk()
	placed, err := desk.Place(t.Context(), workplace.Wanted{Session: "demo"})
	if err != nil {
		t.Fatal(err)
	}
	if !placed.Homeless || !placed.Scratch {
		t.Fatalf("placed = %+v, want a scratch folder without project", placed)
	}
	if err := desk.Undo(t.Context(), placed); err != nil {
		t.Fatal(err)
	}
	if want := []string{"scratch", "remove scratch /ws/scratch/demo"}; !slices.Equal(world.steps, want) {
		t.Fatalf("steps = %v, want %v", world.steps, want)
	}
}

func TestAnExistingWorktreeIsTakenOverWithoutACheckout(t *testing.T) {
	world := newWorld()
	placed, err := world.desk().Place(t.Context(), workplace.Wanted{Session: "demo", Project: "app", Worktree: "/wt/free"})
	if err != nil {
		t.Fatal(err)
	}
	if placed.Folder != "/wt/free" || placed.Branch != "session/first" {
		t.Fatalf("placed = %+v, want the worktree folder and its branch", placed)
	}
	if !slices.Equal(world.steps, []string{"resume /wt/free"}) {
		t.Fatalf("steps = %v, want the worktree resumed and nothing created", world.steps)
	}
}

func TestUndoNeverRemovesAResumedWorktree(t *testing.T) {
	world := newWorld()
	desk := world.desk()
	placed, err := desk.Place(t.Context(), workplace.Wanted{Session: "demo", Project: "app", Worktree: "/wt/free"})
	if err != nil {
		t.Fatal(err)
	}
	world.steps = nil
	if err := desk.Undo(t.Context(), placed); err != nil || len(world.steps) != 0 {
		t.Fatalf("undo = %v after %v, want the resumed worktree kept", err, world.steps)
	}
}

func TestTwoPlacementsOnOneWorktreeLeaveOneWinner(t *testing.T) {
	world := newWorld()
	world.exclusive = true
	desk := world.desk()
	first, err := desk.Place(t.Context(), workplace.Wanted{Session: "one", Project: "app", Worktree: "/wt/free"})
	if err != nil {
		t.Fatal(err)
	}
	_, err = desk.Place(t.Context(), workplace.Wanted{Session: "two", Project: "app", Worktree: "/wt/free"})
	if !errors.Is(err, workplace.ErrTaken) {
		t.Fatalf("second placement = %v, want the worktree taken", err)
	}
	first.Release()
	if world.holding != 0 {
		t.Fatalf("holding = %d after the winner released, want none", world.holding)
	}
}

func TestAWorktreeTakenJustBeforeTheReservationIsRefused(t *testing.T) {
	world := newWorld()
	world.onReserve = func() { world.holder = &workplace.Holder{Session: "faster", Folder: "/wt/free"} }
	_, err := world.desk().Place(t.Context(), workplace.Wanted{Session: "late", Project: "app", Worktree: "/wt/free"})
	if !errors.Is(err, workplace.ErrTaken) {
		t.Fatalf("Place = %v, want the worktree taken", err)
	}
	if world.holding != 0 {
		t.Fatalf("holding = %d after the refusal, want the reservation released", world.holding)
	}
}

func TestAResumedWorktreeIsRecordedUnderItsCleanPath(t *testing.T) {
	world := newWorld()
	placed, err := world.desk().Place(t.Context(), workplace.Wanted{Session: "demo", Project: "app", Worktree: "/wt/./free/"})
	if err != nil {
		t.Fatal(err)
	}
	defer placed.Release()
	if placed.Folder != "/wt/free" {
		t.Fatalf("folder = %q, want the clean path", placed.Folder)
	}
}

func TestAResumeRefusalNamesThePathAndKeepsNoReservation(t *testing.T) {
	world := newWorld()
	world.resumeErr = workplace.ErrNotResumable
	_, err := world.desk().Place(t.Context(), workplace.Wanted{Session: "demo", Project: "app", Worktree: "/wt/gone"})
	if !errors.Is(err, workplace.ErrNotResumable) {
		t.Fatalf("Place = %v, want the worktree not resumable", err)
	}
	got, translated := clitext.NewMessages().ErrorText(i18n.English, err)
	if want := textOf(t, i18n.English, clitext.SessionCreateWorktreeNotFree, clitext.Params{clitext.ParamPath: `"/wt/gone"`}); !translated || !strings.HasPrefix(got, want) {
		t.Fatalf("refusal = %q, want it to open with %q", got, want)
	}
	if world.holding != 0 {
		t.Fatalf("holding = %d after the refusal, want the reservation released", world.holding)
	}
}
