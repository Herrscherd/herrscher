package worktree

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/gitref"

	"github.com/Herrscherd/herrscher/core/gitenv"
	"github.com/Herrscherd/herrscher/core/gitenv/gitenvtest"
)

func TestPathAndBranch(t *testing.T) {
	tests := []struct {
		name       string
		instanceID string
		session    string
		wantPath   string
		wantBranch string
	}{
		{
			name:       "namespaced",
			instanceID: "alice",
			session:    "foo",
			wantPath:   filepath.Join("repo", ".herrscher-sessions", "alice", "foo"),
			wantBranch: "session/alice/foo",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := NewWorktreer(clitext.NewMessages(), tt.instanceID)
			if got := w.Path("repo", tt.session); got != tt.wantPath {
				t.Fatalf("Path = %q, want %q", got, tt.wantPath)
			}
			if got := w.Branch(tt.session); got != tt.wantBranch {
				t.Fatalf("Branch = %q, want %q", got, tt.wantBranch)
			}
		})
	}
}

func TestPathAlwaysCurrentName(t *testing.T) {
	repo := t.TempDir()
	w := NewWorktreer(clitext.NewMessages(), "inst")
	want := filepath.Join(repo, ".herrscher-sessions", "inst", "feat1")

	if err := os.MkdirAll(filepath.Join(repo, ".stray-sessions", "feat1"), 0o755); err != nil {
		t.Fatal(err)
	}
	if got := w.Path(repo, "feat1"); got != want {
		t.Fatalf("Path = %q, want current-name %q", got, want)
	}
}

func initRepo(t *testing.T) string {
	t.Helper()
	return initRepoWith(t)
}

func initRepoWith(t *testing.T, initFlags ...string) string {
	t.Helper()
	dir := t.TempDir()
	for _, args := range [][]string{
		append([]string{"init"}, initFlags...),
		{"config", "user.email", "t@example.com"},
		{"config", "user.name", "t"},
		{"commit", "--allow-empty", "-m", "init"},
	} {
		cmd := gitenv.Command(t.Context(), append([]string{"-C", dir}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, ".gitignore"), []byte("/.herrscher-sessions/\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"add", ".gitignore"},
		{"commit", "-m", "ignore worktree scratch dir"},
	} {
		cmd := gitenv.Command(t.Context(), append([]string{"-C", dir}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	return dir
}

func gitAt(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := gitenv.Command(t.Context(), append([]string{"-C", dir}, args...)...)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %s", args, out)
	}
}

func commitFile(t *testing.T, dir, name, content, msg string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	gitAt(t, dir, "add", ".")
	gitAt(t, dir, "commit", "-m", msg)
}

func TestMergeIntoCleanMerge(t *testing.T) {
	repo := initRepo(t)
	w := NewWorktreer(clitext.NewMessages(), "inst")
	commitFile(t, repo, "f.txt", "base\n", "base file")

	if _, err := w.Create(context.Background(), repo, "worker", ""); err != nil {
		t.Fatal(err)
	}
	wp := w.Path(repo, "worker")
	commitFile(t, wp, "g.txt", "worker\n", "worker work")

	outcome, conflicts, err := w.MergeInto(context.Background(), repo, w.Branch("worker"))
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if outcome != MergeApplied {
		t.Fatalf("outcome = %v, want MergeApplied", outcome)
	}
	if len(conflicts) != 0 {
		t.Fatalf("conflicts = %v, want none", conflicts)
	}
	clean, err := w.IsCleanAt(context.Background(), repo)
	if err != nil {
		t.Fatal(err)
	}
	if !clean {
		t.Fatal("lead worktree not clean after merge")
	}
	if _, err := os.Stat(filepath.Join(repo, "g.txt")); err != nil {
		t.Fatalf("merged file missing: %v", err)
	}
}

func TestMergeIntoConflictAborts(t *testing.T) {
	repo := initRepo(t)
	w := NewWorktreer(clitext.NewMessages(), "inst")
	commitFile(t, repo, "f.txt", "base\n", "base file")

	if _, err := w.Create(context.Background(), repo, "worker", ""); err != nil {
		t.Fatal(err)
	}
	wp := w.Path(repo, "worker")
	commitFile(t, wp, "f.txt", "worker-change\n", "worker edit")

	commitFile(t, repo, "f.txt", "lead-change\n", "lead edit")

	outcome, conflicts, err := w.MergeInto(context.Background(), repo, w.Branch("worker"))
	if err != nil {
		t.Fatalf("conflict must not be an error, got: %v", err)
	}
	if outcome != MergeConflict {
		t.Fatalf("outcome = %v, want MergeConflict", outcome)
	}
	if len(conflicts) == 0 || conflicts[0] != "f.txt" {
		t.Fatalf("conflicts = %v, want [f.txt]", conflicts)
	}
	clean, err := w.IsCleanAt(context.Background(), repo)
	if err != nil {
		t.Fatal(err)
	}
	if !clean {
		t.Fatal("lead worktree not clean after conflict abort")
	}
}

func TestCreateUsesPassedRepo(t *testing.T) {
	repo := initRepo(t)
	w := NewWorktreer(clitext.NewMessages(), "inst")
	path, err := w.Create(context.Background(), repo, "feat1", "")
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	want := filepath.Join(repo, ".herrscher-sessions", "inst", "feat1")
	if path != want {
		t.Fatalf("path = %q, want %q", path, want)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("worktree dir missing: %v", err)
	}
}

func TestCreateReportsCancellationInsteadOfFallingBack(t *testing.T) {
	repo := initRepo(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	path, err := NewWorktreer(clitext.NewMessages(), "inst").Create(ctx, repo, "feat1", "")
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("Create under a cancelled context = %q, %v; want context.Canceled", path, err)
	}
	if _, statErr := os.Stat(filepath.Join(repo, ".herrscher-sessions", "inst", "feat1")); statErr == nil {
		t.Fatal("a cancelled Create left a worktree directory behind")
	}
}

func TestCreateNonGitRepoFallsBack(t *testing.T) {
	w := NewWorktreer(clitext.NewMessages(), "inst")
	path, err := w.Create(context.Background(), t.TempDir(), "feat1", "")
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if path != "" {
		t.Fatalf("non-git repo should yield empty path, got %q", path)
	}
}

func TestRemoveUsesPassedRepo(t *testing.T) {
	repo := initRepo(t)
	w := NewWorktreer(clitext.NewMessages(), "inst")
	if _, err := w.Create(context.Background(), repo, "feat1", ""); err != nil {
		t.Fatalf("Create: %v", err)
	}
	if err := w.Remove(context.Background(), repo, "feat1", false); err != nil {
		t.Fatalf("Remove: %v", err)
	}
	if _, err := os.Stat(filepath.Join(repo, ".herrscher-sessions", "inst", "feat1")); !os.IsNotExist(err) {
		t.Fatalf("worktree should be gone, stat err = %v", err)
	}
}

func TestRemoveForceRecoversEmptyUnregisteredWorktree(t *testing.T) {
	repo := initRepo(t)
	w := NewWorktreer(clitext.NewMessages(), "inst")
	path := w.Path(repo, "orphan")
	if err := os.MkdirAll(path, 0o755); err != nil {
		t.Fatal(err)
	}

	if err := w.Remove(context.Background(), repo, "orphan", true); err != nil {
		t.Fatalf("Remove should recover an empty orphan: %v", err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("empty orphan should be gone, stat err = %v", err)
	}
}

func TestRemoveForceRecoversASessionWhoseSessionsRootIsGone(t *testing.T) {
	repo := initRepo(t)
	w := NewWorktreer(clitext.NewMessages(), "instance")
	path := w.Path(repo, "vanished")
	if _, err := os.Stat(filepath.Dir(path)); !os.IsNotExist(err) {
		t.Fatalf("the sessions root must be absent for this case, stat err = %v", err)
	}

	if err := w.Remove(context.Background(), repo, "vanished", true); err != nil {
		t.Fatalf("Remove should accept a session whose sessions root was deleted: %v", err)
	}
}

func TestRemoveDoesNotRecoverEmptyOrphanWithoutForce(t *testing.T) {
	repo := initRepo(t)
	w := NewWorktreer(clitext.NewMessages(), "inst")
	path := w.Path(repo, "orphan")
	if err := os.MkdirAll(path, 0o755); err != nil {
		t.Fatal(err)
	}

	if err := w.Remove(context.Background(), repo, "orphan", false); err == nil {
		t.Fatal("non-force remove must reject an unregistered orphan")
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("non-force remove deleted the orphan: %v", err)
	}
}

func TestRemoveForceDoesNotRecoverNonEmptyOrphan(t *testing.T) {
	repo := initRepo(t)
	w := NewWorktreer(clitext.NewMessages(), "inst")
	path := w.Path(repo, "orphan")
	if err := os.MkdirAll(path, 0o755); err != nil {
		t.Fatal(err)
	}
	keep := filepath.Join(path, "keep.txt")
	if err := os.WriteFile(keep, []byte("preserve"), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := w.Remove(context.Background(), repo, "orphan", true); err == nil {
		t.Fatal("force remove must reject a non-empty unregistered directory")
	}
	if got, err := os.ReadFile(keep); err != nil || string(got) != "preserve" {
		t.Fatalf("non-empty orphan was changed: got=%q err=%v", got, err)
	}
}

func TestRemoveForceDoesNotRecoverPathOutsideSessionRoot(t *testing.T) {
	repo := initRepo(t)
	w := NewWorktreer(clitext.NewMessages(), "inst")
	name := filepath.Join("..", "outside")
	path := w.Path(repo, name)
	if err := os.MkdirAll(path, 0o755); err != nil {
		t.Fatal(err)
	}

	if err := w.Remove(context.Background(), repo, name, true); err == nil {
		t.Fatal("force remove must reject a path outside the session root")
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("outside directory was deleted: %v", err)
	}
}

func TestRemoveForceRejectsTraversingInstanceID(t *testing.T) {
	repo := initRepo(t)
	outsideRoot := filepath.Join(filepath.Dir(repo), "outside-instance-root")
	path := filepath.Join(outsideRoot, "orphan")
	if err := os.MkdirAll(path, 0o755); err != nil {
		t.Fatal(err)
	}
	instanceID := filepath.Join("..", "..", filepath.Base(outsideRoot))
	w := NewWorktreer(clitext.NewMessages(), instanceID)
	if got := filepath.Clean(w.Path(repo, "orphan")); got != filepath.Clean(path) {
		t.Fatalf("test setup: traversing path = %q, want %q", got, path)
	}

	if err := w.Remove(context.Background(), repo, "orphan", true); err == nil {
		t.Fatal("force remove must reject a traversing instance ID")
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("directory outside the session root was deleted: %v", err)
	}
}

func TestRemoveForceRejectsLinkedSessionsRoot(t *testing.T) {
	repo := initRepo(t)
	externalRoot := t.TempDir()
	path := filepath.Join(externalRoot, "inst", "orphan")
	if err := os.MkdirAll(path, 0o755); err != nil {
		t.Fatal(err)
	}
	makeDirectoryLink(t, filepath.Join(repo, sessionsDir), externalRoot)
	w := NewWorktreer(clitext.NewMessages(), "inst")

	if err := w.Remove(context.Background(), repo, "orphan", true); err == nil {
		t.Fatal("force remove must reject a linked sessions root")
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("directory behind the linked sessions root was deleted: %v", err)
	}
}

func TestRemoveForceRejectsLinkedInstanceRoot(t *testing.T) {
	repo := initRepo(t)
	externalRoot := t.TempDir()
	path := filepath.Join(externalRoot, "orphan")
	if err := os.Mkdir(path, 0o755); err != nil {
		t.Fatal(err)
	}
	sessionsRoot := filepath.Join(repo, sessionsDir)
	if err := os.Mkdir(sessionsRoot, 0o755); err != nil {
		t.Fatal(err)
	}
	makeDirectoryLink(t, filepath.Join(sessionsRoot, "instance"), externalRoot)
	w := NewWorktreer(clitext.NewMessages(), "instance")

	if err := w.Remove(context.Background(), repo, "orphan", true); err == nil {
		t.Fatal("force remove must reject a linked instance root")
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("directory behind the linked instance root was deleted: %v", err)
	}
}

func TestRecoverEmptyOrphanRejectsRegisteredWorktree(t *testing.T) {
	repo := initRepo(t)
	w := NewWorktreer(clitext.NewMessages(), "inst")
	path, err := w.Create(context.Background(), repo, "registered", "")
	if err != nil {
		t.Fatal(err)
	}

	recovered, err := w.recoverEmptyOrphan(context.Background(), repo, "registered")
	if err != nil {
		t.Fatal(err)
	}
	if recovered {
		t.Fatal("registered worktree must never be treated as an orphan")
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("registered worktree was deleted: %v", err)
	}
}

func TestRegisteredWorktreeRecognizesLinkedRepoAlias(t *testing.T) {
	repo := initRepo(t)
	w := NewWorktreer(clitext.NewMessages(), "inst")
	if _, err := w.Create(context.Background(), repo, "registered", ""); err != nil {
		t.Fatal(err)
	}
	alias := filepath.Join(t.TempDir(), "repo-alias")
	makeDirectoryLink(t, alias, repo)
	if _, err := os.Stat(w.Path(alias, "registered")); err != nil {
		t.Fatalf("test setup: registered worktree through alias: %v", err)
	}

	registered, err := w.registeredWorktree(context.Background(), alias, w.Path(alias, "registered"))
	if err != nil {
		t.Fatal(err)
	}
	if !registered {
		t.Fatal("registered worktree must be recognized through a linked repo alias")
	}
}

func TestCreateWithBaseBranchesOffIt(t *testing.T) {
	w := NewWorktreer(clitext.NewMessages(), "inst")
	repo := initRepo(t)
	pa, err := w.Create(context.Background(), repo, "alpha", "")
	if err != nil {
		t.Fatalf("create alpha: %v", err)
	}
	if err = os.WriteFile(filepath.Join(pa, "f.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"add", "."}, {"commit", "-qm", "work"}} {
		if out, runErr := gitenv.Command(t.Context(), append([]string{"-C", pa}, args...)...).CombinedOutput(); runErr != nil {
			t.Fatalf("git %v: %v (%s)", args, runErr, out)
		}
	}
	pb, err := w.Create(context.Background(), repo, "beta", "session/inst/alpha")
	if err != nil {
		t.Fatalf("create beta on base: %v", err)
	}
	if _, err := os.Stat(filepath.Join(pb, "f.txt")); err != nil {
		t.Fatalf("beta did not inherit alpha's committed work: %v", err)
	}
}

func TestCreateWorksInARepositoryWithoutACommit(t *testing.T) {
	repo := t.TempDir()
	gitenvtest.Git(t, repo, "init", "-q", "-b", "main")
	w := NewWorktreer(clitext.NewMessages(), "inst")
	path, err := w.Create(t.Context(), repo, "first", "")
	if err != nil {
		t.Fatalf("create a worktree before the first commit: %v", err)
	}
	if _, statErr := os.Stat(path); statErr != nil {
		t.Fatalf("the worktree is missing: %v", statErr)
	}
}

func TestCreateRejectsFlagLikeBase(t *testing.T) {
	w := NewWorktreer(clitext.NewMessages(), "inst")
	repo := initRepo(t)
	path, err := w.Create(context.Background(), repo, "x", "--lock")
	if !errors.Is(err, gitref.ErrLooksLikeFlag) {
		t.Fatalf("err = %v, want ErrLooksLikeFlag", err)
	}
	if path != "" {
		t.Fatalf("path = %q, want empty", path)
	}
	if _, statErr := os.Stat(w.Path(repo, "x")); !os.IsNotExist(statErr) {
		t.Fatalf("worktree dir should not have been created, stat err = %v", statErr)
	}
	exists, err := w.BranchExistsAt(context.Background(), repo, w.Branch("x"))
	if err != nil || exists {
		t.Fatalf("branch should not have been created: exists=%v err=%v", exists, err)
	}
}

func TestBranchExistsAt(t *testing.T) {
	w := NewWorktreer(clitext.NewMessages(), "inst")
	repo := initRepo(t)
	pathAlpha, err := w.Create(context.Background(), repo, "alpha", "")
	if err != nil {
		t.Fatalf("create alpha: %v", err)
	}
	exists, err := w.BranchExistsAt(context.Background(), pathAlpha, "session/inst/alpha")
	if err != nil || !exists {
		t.Fatalf("session/alpha should exist: exists=%v err=%v", exists, err)
	}
	exists, err = w.BranchExistsAt(context.Background(), pathAlpha, "session/nope")
	if err != nil || exists {
		t.Fatalf("session/nope should not exist: exists=%v err=%v", exists, err)
	}
}

func TestBranchExistsAtNonRepoErrors(t *testing.T) {
	w := NewWorktreer(clitext.NewMessages(), "inst")
	_, err := w.BranchExistsAt(context.Background(), t.TempDir(), "session/x")
	if err == nil {
		t.Fatal("expected error for non-repo path, got nil")
	}
}

func TestIsCleanAt(t *testing.T) {
	w := NewWorktreer(clitext.NewMessages(), "inst")
	repo := initRepo(t)
	p, err := w.Create(context.Background(), repo, "alpha", "")
	if err != nil {
		t.Fatal(err)
	}
	clean, err := w.IsCleanAt(context.Background(), p)
	if err != nil || !clean {
		t.Fatalf("fresh worktree should be clean: clean=%v err=%v", clean, err)
	}
	if err = os.WriteFile(filepath.Join(p, "dirty.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	clean, err = w.IsCleanAt(context.Background(), p)
	if err != nil {
		t.Fatal(err)
	}
	if clean {
		t.Fatal("worktree with an untracked file should be dirty")
	}
}

func TestASessionThatComesBackReturnsToItsBranch(t *testing.T) {
	repo := initRepo(t)
	w := NewWorktreer(clitext.NewMessages(), "inst")

	p, err := w.Create(context.Background(), repo, "ch-1", "")
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if err = os.WriteFile(filepath.Join(p, "work.txt"), []byte("done"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"add", "."}, {"commit", "-m", "the work"}} {
		if out, runErr := gitenv.Command(t.Context(), append([]string{"-C", p}, args...)...).CombinedOutput(); runErr != nil {
			t.Fatalf("git %v: %v\n%s", args, runErr, out)
		}
	}
	if err = w.Remove(context.Background(), repo, "ch-1", false); err != nil {
		t.Fatalf("Remove: %v", err)
	}

	p2, err := w.Create(context.Background(), repo, "ch-1", "")
	if err != nil {
		t.Fatalf("Create again: %v", err)
	}
	if _, err := os.Stat(filepath.Join(p2, "work.txt")); err != nil {
		t.Fatalf("the work did not come back: %v", err)
	}
}

func TestANewSessionStillBranchesFromItsBase(t *testing.T) {
	repo := initRepo(t)
	w := NewWorktreer(clitext.NewMessages(), "inst")

	first, err := w.Create(context.Background(), repo, "a", "")
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if err = os.WriteFile(filepath.Join(first, "a.txt"), []byte("a"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"add", "."}, {"commit", "-m", "a"}} {
		if out, runErr := gitenv.Command(t.Context(), append([]string{"-C", first}, args...)...).CombinedOutput(); runErr != nil {
			t.Fatalf("git %v: %v\n%s", args, runErr, out)
		}
	}

	second, err := w.Create(context.Background(), repo, "b", w.Branch("a"))
	if err != nil {
		t.Fatalf("Create with base: %v", err)
	}
	if _, err := os.Stat(filepath.Join(second, "a.txt")); err != nil {
		t.Fatalf("the handoff did not continue the base tip: %v", err)
	}
}

func TestABranchAlreadyCheckedOutIsStillAnError(t *testing.T) {
	repo := initRepo(t)
	w := NewWorktreer(clitext.NewMessages(), "inst")
	gitAt(t, repo, "worktree", "add", filepath.Join(t.TempDir(), "elsewhere"), "-b", w.Branch("live"))

	if _, err := w.Create(context.Background(), repo, "live", ""); err == nil {
		t.Fatal("want an error: the branch is checked out by another worktree")
	}
}

func TestRemoveAtRefusesARecordedPathOutsideTheSessionsRoot(t *testing.T) {
	repo := initRepo(t)
	outside := filepath.Join(t.TempDir(), "victim")
	if err := os.Mkdir(outside, 0o700); err != nil {
		t.Fatal(err)
	}
	w := NewWorktreer(clitext.NewMessages(), "inst")

	if err := w.RemoveAt(context.Background(), repo, outside, true); err == nil {
		t.Fatal("a recorded path outside the sessions root must be refused")
	}
	if _, err := os.Stat(outside); err != nil {
		t.Fatalf("the refused removal must leave %s in place: %v", outside, err)
	}
}
