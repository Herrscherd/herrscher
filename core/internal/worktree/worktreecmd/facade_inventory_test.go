package worktreecmd_test

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/Herrscherd/herrscher/core/gitenv/gitenvtest"
	"github.com/Herrscherd/herrscher/core/internal/worktree"
	"github.com/Herrscherd/herrscher/core/internal/worktree/worktreecmd"
)

const hostTestInstance = "ab12"

type listedWorktree struct {
	Path      string  `json:"path"`
	Session   *string `json:"session"`
	FreeSince *int64  `json:"freeSince"`
	Missing   bool    `json:"missing"`
}

type listedWorktrees struct {
	Worktrees []listedWorktree `json:"worktrees"`
}

func sessionPathOn(repo, name string) string {
	return filepath.Join(repo, ".herrscher-sessions", hostTestInstance, name)
}

func addBranchWorktree(t *testing.T, repo, name string) string {
	t.Helper()
	path := sessionPathOn(repo, name)
	gitenvtest.Git(t, repo, "worktree", "add", "-q", "-b", "session/"+name, path, "HEAD")
	return path
}

func addDetachedWorktree(t *testing.T, repo, name string) string {
	t.Helper()
	path := sessionPathOn(repo, name)
	gitenvtest.Git(t, repo, "worktree", "add", "-q", "--detach", path, "HEAD")
	return path
}

func askHost(t *testing.T, order string, request, reply any) {
	t.Helper()
	raw, err := json.Marshal(request)
	if err != nil {
		t.Fatal(err)
	}
	world := &facadeWorld{sent: string(raw)}
	if err := world.run(t, order, "--instance", hostTestInstance); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(world.out.Bytes(), reply); err != nil {
		t.Fatalf("the answer of %s is not JSON: %v\n%s", order, err, world.out.String())
	}
}

func hostInventory(t *testing.T, request worktree.InventoryRequest) listedWorktrees {
	t.Helper()
	var listed listedWorktrees
	askHost(t, worktree.InventorySub, request, &listed)
	return listed
}

func findListed(t *testing.T, listed listedWorktrees, path string) listedWorktree {
	t.Helper()
	for _, found := range listed.Worktrees {
		if found.Path == path {
			return found
		}
	}
	t.Fatalf("%s is not listed in %+v", path, listed.Worktrees)
	return listedWorktree{}
}

func TestInventoryListsAFreeWorktreeWithoutASession(t *testing.T) {
	repo := gitenvtest.NewRepo(t, "main")
	path := addBranchWorktree(t, repo, "s1")

	found := findListed(t, hostInventory(t, worktree.InventoryRequest{Repos: []string{repo}}), path)
	if found.Session != nil || found.FreeSince == nil {
		t.Fatalf("free worktree = %+v, want no session and a free since", found)
	}
}

func TestInventoryNamesTheSessionHoldingAWorktreeWithoutAFreeSince(t *testing.T) {
	repo := gitenvtest.NewRepo(t, "main")
	path := addBranchWorktree(t, repo, "s1")
	request := worktree.InventoryRequest{Repos: []string{repo}, Occupants: []worktree.OccupantRequest{{Session: "holder", Path: path}}}

	found := findListed(t, hostInventory(t, request), path)
	if found.Session == nil || *found.Session != "holder" || found.FreeSince != nil {
		t.Fatalf("held worktree = %+v, want session holder and no free since", found)
	}
}

func TestInventoryNamesAnArchivedSessionOfItsWorktree(t *testing.T) {
	repo := gitenvtest.NewRepo(t, "main")
	path := addBranchWorktree(t, repo, "s1")
	request := worktree.InventoryRequest{Repos: []string{repo}, Occupants: []worktree.OccupantRequest{{Session: "old", Path: path, Archived: true}}}

	found := findListed(t, hostInventory(t, request), path)
	if found.Session == nil || *found.Session != "old" {
		t.Fatalf("archived session = %+v, want the session named", found.Session)
	}
}

func TestInventoryNamesTheSessionWhoseFolderIsMissing(t *testing.T) {
	repo := gitenvtest.NewRepo(t, "main")
	gone := sessionPathOn(repo, "gone")
	request := worktree.InventoryRequest{Repos: []string{repo}, Occupants: []worktree.OccupantRequest{{Session: "lost", Path: gone}}}

	found := findListed(t, hostInventory(t, request), gone)
	if !found.Missing || found.Session == nil || *found.Session != "lost" {
		t.Fatalf("missing folder = %+v, want missing with its session named", found)
	}
}

func TestInventorySkipsARepositoryThatIsMissing(t *testing.T) {
	repo := gitenvtest.NewRepo(t, "main")
	path := addBranchWorktree(t, repo, "s1")
	absent := filepath.Join(t.TempDir(), "absent")

	found := findListed(t, hostInventory(t, worktree.InventoryRequest{Repos: []string{absent, repo}}), path)
	if found.Path != path {
		t.Fatalf("the worktree of the present repository is not listed: %+v", found)
	}
}

func TestTheFacadeRefusesAnUnreadableRequest(t *testing.T) {
	for _, order := range []string{worktree.InventorySub, worktree.DiscardSub} {
		world := &facadeWorld{sent: "not json"}
		if err := world.run(t, order, "--instance", hostTestInstance); err == nil || world.out.Len() != 0 {
			t.Errorf("%s = %v and answered %q, want the refusal alone", order, err, world.out.String())
		}
	}
}

func TestTheFacadeReadsNoRequestOfAnInvalidInstance(t *testing.T) {
	for _, order := range []string{worktree.InventorySub, worktree.DiscardSub} {
		world := &facadeWorld{sent: "{}"}
		refused, ok := errors.AsType[*worktreecmd.InvalidInstanceError](world.run(t, order, "--instance", "../x"))
		if !ok || refused.Instance != "../x" {
			t.Errorf("%s was not refused for its instance", order)
		}
	}
}

func discardOn(t *testing.T, repo, path string, force bool, occupants ...worktree.OccupantRequest) worktree.DiscardReply {
	t.Helper()
	var reply worktree.DiscardReply
	askHost(t, worktree.DiscardSub, worktree.DiscardRequest{
		InventoryRequest: worktree.InventoryRequest{Repos: []string{repo}, Occupants: occupants},
		Path:             path,
		Force:            force,
	}, &reply)
	return reply
}

func requireHostRefusal(t *testing.T, reply worktree.DiscardReply, refusal worktree.Refusal, about string) {
	t.Helper()
	if reply.Refused != string(refusal) || reply.About != about || reply.Removed {
		t.Fatalf("reply = %+v, want the refusal %q about %s", reply, refusal, about)
	}
}

func TestDiscardRefusesAnOrphanCommitWithoutForce(t *testing.T) {
	repo := gitenvtest.NewRepo(t, "main")
	path := addDetachedWorktree(t, repo, "s2")
	gitenvtest.Git(t, path, "commit", "-q", "--allow-empty", "-m", "orphan")
	short := gitenvtest.Git(t, path, "rev-parse", "--short", "HEAD")

	requireHostRefusal(t, discardOn(t, repo, path, false), worktree.RefusedOrphanCommit, short)
}

func TestDiscardRefusesADirtyWorktreeWithoutForce(t *testing.T) {
	repo := gitenvtest.NewRepo(t, "main")
	path := addBranchWorktree(t, repo, "s3")
	if err := os.WriteFile(filepath.Join(path, "README"), []byte("changed\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	gitenvtest.Git(t, path, "add", "README")

	requireHostRefusal(t, discardOn(t, repo, path, false), worktree.RefusedUncommitted, path)
}

func TestDiscardRefusesABrokenFolder(t *testing.T) {
	repo := gitenvtest.NewRepo(t, "main")
	path := sessionPathOn(repo, "s4")
	if err := os.MkdirAll(path, 0o700); err != nil {
		t.Fatal(err)
	}

	requireHostRefusal(t, discardOn(t, repo, path, false), worktree.RefusedBrokenWorktree, path)
}

func TestDiscardRefusesAHeldWorktreeEvenWithForce(t *testing.T) {
	repo := gitenvtest.NewRepo(t, "main")
	path := addBranchWorktree(t, repo, "s5")

	reply := discardOn(t, repo, path, true, worktree.OccupantRequest{Session: "holder", Path: path})
	requireHostRefusal(t, reply, worktree.RefusedOccupied, "holder")
}

func TestDiscardRemovesACleanWorktreeAndKeepsItsBranch(t *testing.T) {
	repo := gitenvtest.NewRepo(t, "main")
	path := addBranchWorktree(t, repo, "s6")

	if reply := discardOn(t, repo, path, false); !reply.Removed {
		t.Fatalf("reply = %+v, want the worktree removed", reply)
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("the folder is still there: %v", err)
	}
	if branches := gitenvtest.Git(t, repo, "branch", "--list", "session/s6"); branches != "session/s6" {
		t.Fatalf("the branch session/s6 was removed with the worktree: %q", branches)
	}
}
