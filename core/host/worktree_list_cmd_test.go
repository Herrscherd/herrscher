package host

import (
	"encoding/json"
	"path/filepath"
	"testing"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/worktree"
)

const worktreeListInstance = "ab12"

type listedWorktree struct {
	Path    string  `json:"path"`
	Repo    string  `json:"repo"`
	Session *string `json:"session"`
	Missing bool    `json:"missing"`
	Branch  string  `json:"branch"`
	Base    string  `json:"base"`
	Head    string  `json:"head"`
	Dirty   bool    `json:"dirty"`
	Merged  *bool   `json:"merged"`
}

func worktreeListFixture(t *testing.T) (string, *state.State) {
	t.Helper()
	repo := filepath.Join(t.TempDir(), "work")
	gitIn(t.Context(), t, t.TempDir(), "init", "-q", "-b", "main", repo)
	commitFrame(t, repo, "v1\n")
	return repo, prState(t, repo, "")
}

func managedWorktree(t *testing.T, repo, name string) string {
	t.Helper()
	path := filepath.Join(repo, ".herrscher-sessions", worktreeListInstance, name)
	gitIn(t.Context(), t, repo, "worktree", "add", "-q", "-b", "session/"+worktreeListInstance+"/"+name, path, "main")
	return path
}

func worktreeRegistry(t *testing.T, st *state.State) *cli.Registry {
	t.Helper()
	reg := cli.NewRegistry(clitext.NewMessages())
	worktrees := worktree.NewWorktreer(clitext.NewMessages(), worktreeListInstance)
	if err := addVerbs(reg, worktreeListVerb(st, worktrees, worktreeListInstance)); err != nil {
		t.Fatal(err)
	}
	return reg
}

func listWorktreesOutput(t *testing.T, reg *cli.Registry) []listedWorktree {
	t.Helper()
	res, err := reg.Dispatch(t.Context(), []string{nsWorktree, "list"})
	if err != nil {
		t.Fatal(err)
	}
	out, err := cli.Plain(res, nil)
	if err != nil {
		t.Fatal(err)
	}
	var view struct {
		Worktrees []listedWorktree `json:"worktrees"`
	}
	if err := json.Unmarshal([]byte(out), &view); err != nil {
		t.Fatalf("output is not JSON: %v\n%s", err, out)
	}
	return view.Worktrees
}

func worktreeAt(t *testing.T, list []listedWorktree, path string) listedWorktree {
	t.Helper()
	for _, wt := range list {
		if wt.Path == path {
			return wt
		}
	}
	t.Fatalf("no worktree at %s in %+v", path, list)
	return listedWorktree{}
}

func allSessionsJSON(t *testing.T, st *state.State) string {
	t.Helper()
	b, err := json.Marshal(st.SnapshotSessions())
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestWorktreeListReportsLinkedAndOrphanWorktrees(t *testing.T) {
	repo, st := worktreeListFixture(t)
	linked := managedWorktree(t, repo, "linked")
	commitFrame(t, linked, "v2\n")
	orphan := managedWorktree(t, repo, "old")
	if err := st.AddSession(state.Session{Name: "linked", ChannelID: "chan-linked", Worktree: linked}); err != nil {
		t.Fatal(err)
	}

	list := listWorktreesOutput(t, worktreeRegistry(t, st))
	got := worktreeAt(t, list, linked)
	if got.Session == nil || *got.Session != "linked" || got.Branch != "session/ab12/linked" || got.Base != "main" {
		t.Fatalf("linked = %+v", got)
	}
	if got.Merged == nil || *got.Merged || got.Dirty || len(got.Head) != 40 {
		t.Fatalf("linked state = %+v", got)
	}
	old := worktreeAt(t, list, orphan)
	if old.Session != nil || old.Merged == nil || !*old.Merged || old.Branch != "session/ab12/old" {
		t.Fatalf("orphan = %+v", old)
	}
}

func TestWorktreeListReportsDirtyAndMissingWorktrees(t *testing.T) {
	repo, st := worktreeListFixture(t)
	linked := managedWorktree(t, repo, "linked")
	writeFrame(t, linked, "edited\n")
	missing := filepath.Join(repo, ".herrscher-sessions", worktreeListInstance, "gone")
	if err := st.AddSession(state.Session{Name: "linked", ChannelID: "chan-linked", Worktree: linked}); err != nil {
		t.Fatal(err)
	}
	if err := st.AddSession(state.Session{Name: "gone", ChannelID: "chan-gone", Worktree: missing}); err != nil {
		t.Fatal(err)
	}

	list := listWorktreesOutput(t, worktreeRegistry(t, st))
	if got := worktreeAt(t, list, linked); !got.Dirty {
		t.Fatalf("linked with an edited file not dirty: %+v", got)
	}
	gone := worktreeAt(t, list, missing)
	if !gone.Missing || gone.Branch != "" || gone.Merged != nil {
		t.Fatalf("missing = %+v", gone)
	}
}

func TestWorktreeListLeavesStateUntouched(t *testing.T) {
	repo, st := worktreeListFixture(t)
	linked := managedWorktree(t, repo, "linked")
	if err := st.AddSession(state.Session{Name: "linked", ChannelID: "chan-linked", Worktree: linked}); err != nil {
		t.Fatal(err)
	}
	before := allSessionsJSON(t, st)

	listWorktreesOutput(t, worktreeRegistry(t, st))

	if after := allSessionsJSON(t, st); after != before {
		t.Fatalf("sessions changed:\nbefore %s\nafter  %s", before, after)
	}
}
