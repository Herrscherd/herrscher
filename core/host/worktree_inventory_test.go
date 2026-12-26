package host

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/worktree"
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

func runHostGit(t *testing.T, args ...string) {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "git", args...)
	cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=test", "GIT_AUTHOR_EMAIL=test@example.invalid", "GIT_COMMITTER_NAME=test", "GIT_COMMITTER_EMAIL=test@example.invalid")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func newHostRepo(t *testing.T) string {
	t.Helper()
	repo := filepath.Join(t.TempDir(), "repo")
	runHostGit(t, "init", "-q", "-b", "main", repo)
	if err := os.WriteFile(filepath.Join(repo, "README"), []byte("x\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	runHostGit(t, "-C", repo, "add", "README")
	runHostGit(t, "-C", repo, "-c", "commit.gpgsign=false", "commit", "-q", "-m", "init")
	return repo
}

func sessionPathOn(repo, name string) string {
	return filepath.Join(repo, ".herrscher-sessions", hostTestInstance, name)
}

func addBranchWorktree(t *testing.T, repo, name string) string {
	t.Helper()
	path := sessionPathOn(repo, name)
	runHostGit(t, "-C", repo, "worktree", "add", "-q", "-b", "session/"+name, path, "HEAD")
	return path
}

func addDetachedWorktree(t *testing.T, repo, name string) string {
	t.Helper()
	path := sessionPathOn(repo, name)
	runHostGit(t, "-C", repo, "worktree", "add", "-q", "--detach", path, "HEAD")
	return path
}

func hostInventory(t *testing.T, request worktree.InventoryRequest) listedWorktrees {
	t.Helper()
	raw, err := json.Marshal(request)
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := inventoryWorktrees(context.Background(), clitext.NewMessages(), hostTestInstance, bytes.NewReader(raw), &out); err != nil {
		t.Fatal(err)
	}
	var listed listedWorktrees
	if err := json.Unmarshal(out.Bytes(), &listed); err != nil {
		t.Fatalf("the answer is not JSON: %v\n%s", err, out.String())
	}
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
	repo := newHostRepo(t)
	path := addBranchWorktree(t, repo, "s1")

	found := findListed(t, hostInventory(t, worktree.InventoryRequest{Repos: []string{repo}}), path)
	if found.Session != nil || found.FreeSince == nil {
		t.Fatalf("free worktree = %+v, want no session and a free since", found)
	}
}

func TestInventoryNamesTheSessionHoldingAWorktreeWithoutAFreeSince(t *testing.T) {
	repo := newHostRepo(t)
	path := addBranchWorktree(t, repo, "s1")
	request := worktree.InventoryRequest{Repos: []string{repo}, Occupants: []worktree.OccupantRequest{{Session: "holder", Path: path}}}

	found := findListed(t, hostInventory(t, request), path)
	if found.Session == nil || *found.Session != "holder" || found.FreeSince != nil {
		t.Fatalf("held worktree = %+v, want session holder and no free since", found)
	}
}

func TestInventoryNamesAnArchivedSessionOfItsWorktree(t *testing.T) {
	repo := newHostRepo(t)
	path := addBranchWorktree(t, repo, "s1")
	request := worktree.InventoryRequest{Repos: []string{repo}, Occupants: []worktree.OccupantRequest{{Session: "old", Path: path, Archived: true}}}

	found := findListed(t, hostInventory(t, request), path)
	if found.Session == nil || *found.Session != "old" {
		t.Fatalf("archived session = %+v, want the session named", found.Session)
	}
}

func TestInventoryNamesTheSessionWhoseFolderIsMissing(t *testing.T) {
	repo := newHostRepo(t)
	gone := sessionPathOn(repo, "gone")
	request := worktree.InventoryRequest{Repos: []string{repo}, Occupants: []worktree.OccupantRequest{{Session: "lost", Path: gone}}}

	found := findListed(t, hostInventory(t, request), gone)
	if !found.Missing || found.Session == nil || *found.Session != "lost" {
		t.Fatalf("missing folder = %+v, want missing with its session named", found)
	}
}

func TestInventorySkipsARepositoryThatIsMissing(t *testing.T) {
	repo := newHostRepo(t)
	path := addBranchWorktree(t, repo, "s1")
	absent := filepath.Join(t.TempDir(), "absent")

	found := findListed(t, hostInventory(t, worktree.InventoryRequest{Repos: []string{absent, repo}}), path)
	if found.Path != path {
		t.Fatalf("the worktree of the present repository is not listed: %+v", found)
	}
}

func TestInventoryRefusesAnUnreadableRequest(t *testing.T) {
	var out bytes.Buffer
	err := inventoryWorktrees(context.Background(), clitext.NewMessages(), hostTestInstance, strings.NewReader("not json"), &out)
	if err == nil {
		t.Fatal("an unreadable request was answered")
	}
	if out.Len() != 0 {
		t.Fatalf("an unreadable request wrote %q", out.String())
	}
}

func discardOn(t *testing.T, repo, path string, force bool, occupants ...worktree.OccupantRequest) worktree.DiscardReply {
	t.Helper()
	raw, err := json.Marshal(worktree.DiscardRequest{
		InventoryRequest: worktree.InventoryRequest{Repos: []string{repo}, Occupants: occupants},
		Path:             path,
		Force:            force,
	})
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := discardWorktree(context.Background(), clitext.NewMessages(), hostTestInstance, bytes.NewReader(raw), &out); err != nil {
		t.Fatal(err)
	}
	var reply worktree.DiscardReply
	if err := json.Unmarshal(out.Bytes(), &reply); err != nil {
		t.Fatalf("the reply is not JSON: %v\n%s", err, out.String())
	}
	return reply
}

func requireHostRefusal(t *testing.T, reply worktree.DiscardReply, refusal worktree.Refusal, about string) {
	t.Helper()
	if reply.Refused != string(refusal) || reply.About != about || reply.Removed {
		t.Fatalf("reply = %+v, want the refusal %q about %s", reply, refusal, about)
	}
}

func TestDiscardRefusesAnOrphanCommitWithoutForce(t *testing.T) {
	repo := newHostRepo(t)
	path := addDetachedWorktree(t, repo, "s2")
	runHostGit(t, "-C", path, "-c", "commit.gpgsign=false", "commit", "-q", "--allow-empty", "-m", "orphan")
	short, err := exec.CommandContext(t.Context(), "git", "-C", path, "rev-parse", "--short", "HEAD").Output()
	if err != nil {
		t.Fatal(err)
	}

	requireHostRefusal(t, discardOn(t, repo, path, false), worktree.RefusedOrphanCommit, strings.TrimSpace(string(short)))
}

func TestDiscardRefusesADirtyWorktreeWithoutForce(t *testing.T) {
	repo := newHostRepo(t)
	path := addBranchWorktree(t, repo, "s3")
	if err := os.WriteFile(filepath.Join(path, "README"), []byte("changed\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	requireHostRefusal(t, discardOn(t, repo, path, false), worktree.RefusedUncommitted, path)
}

func TestDiscardRefusesABrokenFolder(t *testing.T) {
	repo := newHostRepo(t)
	path := sessionPathOn(repo, "s4")
	if err := os.MkdirAll(path, 0o700); err != nil {
		t.Fatal(err)
	}

	requireHostRefusal(t, discardOn(t, repo, path, false), worktree.RefusedBrokenWorktree, path)
}

func TestDiscardRefusesAHeldWorktreeEvenWithForce(t *testing.T) {
	repo := newHostRepo(t)
	path := addBranchWorktree(t, repo, "s5")

	reply := discardOn(t, repo, path, true, worktree.OccupantRequest{Session: "holder", Path: path})
	requireHostRefusal(t, reply, worktree.RefusedOccupied, "holder")
}

func TestDiscardRemovesACleanWorktreeAndKeepsItsBranch(t *testing.T) {
	repo := newHostRepo(t)
	path := addBranchWorktree(t, repo, "s6")

	if reply := discardOn(t, repo, path, false); !reply.Removed {
		t.Fatalf("reply = %+v, want the worktree removed", reply)
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("the folder is still there: %v", err)
	}
	branches, err := exec.CommandContext(t.Context(), "git", "-C", repo, "branch", "--list", "session/s6").Output()
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(strings.Fields(string(branches)), "session/s6") {
		t.Fatalf("the branch session/s6 was removed with the worktree: %q", branches)
	}
}
