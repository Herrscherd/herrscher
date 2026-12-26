package workplace_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/internal/session/workplace"
)

func held() workplace.Held {
	return workplace.Held{Session: "demo", Repository: "app", Folder: "/wt/demo"}
}

func leave(t *testing.T, world *world, folder workplace.Held, force bool) error {
	t.Helper()
	leaving, err := world.desk().Leave(folder)
	if err != nil {
		t.Fatal(err)
	}
	return leaving.Remove(t.Context(), force)
}

func TestLeavingRemovesTheFolderOfTheSession(t *testing.T) {
	scratch := held()
	scratch.Scratch = true
	for _, tc := range []struct {
		name  string
		held  workplace.Held
		force bool
		want  []string
	}{
		{name: "a working copy", held: held(), want: []string{"remove /wt/demo"}},
		{name: "by force", held: held(), force: true, want: []string{"remove by force /wt/demo"}},
		{name: "a scratch folder", held: scratch, want: []string{"remove scratch /wt/demo"}},
		{name: "the repository itself", held: workplace.Held{Session: "demo", Repository: "app"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			world := newWorld()
			if err := leave(t, world, tc.held, tc.force); err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(world.steps, tc.want) {
				t.Fatalf("steps = %v, want %v", world.steps, tc.want)
			}
		})
	}
}

func TestACopyThatHoldsWorkIsKeptWithItsRealBranch(t *testing.T) {
	world := newWorld()
	world.removeErr = errors.New("worktree has uncommitted changes")
	kept, ok := errors.AsType[*workplace.DirtyError](leave(t, world, held(), false))
	if !ok || kept.KeptBranch() != "session/first" || !errors.Is(kept, world.removeErr) {
		t.Fatalf("remove = %v, want the copy kept with session/first", kept)
	}
	if want := "worktree has uncommitted changes; commit, or close with force:true to discard (branch session/first is kept)"; kept.Error() != want {
		t.Fatalf("Error() = %q, want %q", kept, want)
	}
	notice := kept.Notice()
	if notice.Code != contracts.CodeSessionCloseDirty || len(notice.Args) != 1 || notice.Args[0].Name() != "Name" || notice.Args[0].Value() != "demo" {
		t.Fatalf("notice = %+v, want the dirty close of demo", notice)
	}
}

func TestAFolderTheMachineDidNotMakeKeepsItsOwnRefusal(t *testing.T) {
	world := newWorld()
	world.removeErr = workplace.ErrUnmanaged
	err := leave(t, world, held(), false)
	if _, dirty := errors.AsType[*workplace.DirtyError](err); dirty || !errors.Is(err, workplace.ErrUnmanaged) {
		t.Fatalf("remove = %v, want ErrUnmanaged alone", err)
	}
}

func TestAFolderAnotherSessionRecordsIsNotLeft(t *testing.T) {
	world := newWorld()
	world.holder = &workplace.Holder{Session: "beta", Folder: "/wt/demo/"}
	_, err := world.desk().Leave(held())
	if !errors.Is(err, workplace.ErrShared) {
		t.Fatalf("Leave = %v, want ErrShared", err)
	}
	for _, named := range []string{`"demo"`, `"beta"`, `"/wt/demo"`, `"/wt/demo/"`, "/state.json"} {
		if !strings.Contains(err.Error(), named) {
			t.Errorf("refusal %q does not name %s", err, named)
		}
	}
}

func TestOnlyALocalWorkingCopyIsReservedForAResume(t *testing.T) {
	away, scratch := held(), held()
	away.Host, scratch.Scratch = "box", true
	for _, tc := range []struct {
		name string
		held workplace.Held
		want int
	}{
		{name: "a working copy here", held: held(), want: 1},
		{name: "on another host", held: away},
		{name: "a scratch folder", held: scratch},
		{name: "the repository itself", held: workplace.Held{Session: "demo"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			world := newWorld()
			release, err := world.desk().Reserve(tc.held)
			if err != nil || world.holding != tc.want {
				t.Fatalf("Reserve = %v with %d held, want %d", err, world.holding, tc.want)
			}
			release()
			if world.holding != 0 {
				t.Fatalf("%d reservation(s) left after the release", world.holding)
			}
		})
	}
}

func TestAReservedFolderRefusesTheResume(t *testing.T) {
	world := newWorld()
	world.reserveErr = workplace.ErrReserved
	if _, err := world.desk().Reserve(held()); !errors.Is(err, workplace.ErrTaken) {
		t.Fatalf("Reserve = %v, want ErrTaken", err)
	}
}

func TestASharedAgentRefusalNamesTheAgent(t *testing.T) {
	err := &workplace.SharedAgentError{Agent: "revue"}
	if want := `session create with agent "revue" cannot be shared: an agent needs a place of its own, and shared:true runs in the main checkout`; err.Error() != want {
		t.Fatalf("Error() = %q, want %q", err, want)
	}
	notice := err.Notice()
	if notice.Code != contracts.CodeSharedAgent || len(notice.Args) != 1 || notice.Args[0].Name() != "Agent" || notice.Args[0].Value() != "revue" {
		t.Fatalf("notice = %+v, want the shared agent revue", notice)
	}
}
