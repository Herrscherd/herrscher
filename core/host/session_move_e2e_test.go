//go:build !windows

package host

import (
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/conversation"
	"github.com/Herrscherd/herrscher/core/internal/manager"
	"github.com/Herrscherd/herrscher/core/internal/sessionmove"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/worktree"
	"github.com/Herrscherd/herrscher/core/service"
)

const (
	moveSnapshotScript = `cd "$1" && git rev-parse HEAD && git status --porcelain && git ls-files -z -c -o --exclude-standard | xargs -0 -r sha256sum`
	moveSessionName    = "alpha"
	moveProject        = "app"
	moveInstance       = "e2e"
	moveToken          = "e2e-move-conversation"
	moveCutAfterBytes  = 16
)

var errLinkCut = errors.New("the ssh link was cut in the middle of the transfer")

type moveWorld struct {
	t        *testing.T
	st       *state.State
	placer   hostPlacer
	host     state.Host
	local    string
	restarts []string
}

func newMoveWorld(t *testing.T, target string) *moveWorld {
	t.Helper()
	ctx := t.Context()
	src := sourceRoot(t)
	isolateMoveHome(t)
	st := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	if err := st.SetSource(src); err != nil {
		t.Fatal(err)
	}
	workspace := t.TempDir()
	if err := st.SetWorkspace(workspace); err != nil {
		t.Fatal(err)
	}
	host := provisionE2EHost(ctx, t, st, target, src)
	initE2EProject(t, workspace)
	placer := newHostPlacer(newHostMessages(), clitext.NewMessages(), testLanguage(), io.Discard, st, noMultiplexingLayout(), moveInstance, worktree.NewWorktreer(clitext.NewMessages(), moveInstance), func() string { return service.SourceVersion(ctx, src) }, agent.Workspaces{})
	repo := host.Workspace + "/" + moveProject
	if err := placer.EnsureProject(ctx, moveInstance, moveProject, repo); err != nil {
		t.Fatalf("clone onto the host: %v", err)
	}
	return &moveWorld{t: t, st: st, placer: placer, host: host, local: workspace}
}

func (w *moveWorld) startSession() string {
	w.t.Helper()
	path, err := w.placer.local.Create(w.t.Context(), manager.RepoFor(w.local, moveProject), moveSessionName, "")
	if err != nil {
		w.t.Fatalf("local worktree: %v", err)
	}
	writeMoveFile(w.t, filepath.Join(path, ".gitignore"), "build/\n")
	writeMoveFile(w.t, filepath.Join(path, "README.md"), "e2e\nlocal commit\n")
	mustGit(w.t, path, "add", "-A")
	mustGit(w.t, path, "commit", "-qm", "local work")
	writeMoveFile(w.t, filepath.Join(path, "README.md"), "e2e\nlocal commit\nuncommitted\n")
	writeMoveFile(w.t, filepath.Join(path, "notes.txt"), "untracked\n")
	writeMoveFile(w.t, filepath.Join(path, "build", "out.bin"), "ignored\n")
	writeMoveFile(w.t, mustTranscriptPath(w.t, os.Getenv("HOME"), path, moveToken), "conversation\n")
	if err := w.st.AddSessionInSlot(state.Session{Person: state.LocalPersonID, Name: moveSessionName, Vendor: e2eBackend(w.t), ResumeToken: moveToken, Worktree: path, Project: moveProject, Repo: moveProject}, nil); err != nil {
		w.t.Fatal(err)
	}
	return path
}

func isolateMoveHome(t *testing.T) {
	t.Helper()
	out, err := exec.CommandContext(t.Context(), "go", "env", "GOMODCACHE", "GOCACHE").Output()
	if err != nil {
		t.Fatalf("go env: %v", err)
	}
	dirs := strings.Split(strings.TrimSpace(string(out)), "\n")
	if len(dirs) != 2 {
		t.Fatalf("go env printed %q, want the module and build caches", out)
	}
	t.Setenv("GOMODCACHE", dirs[0])
	t.Setenv("GOCACHE", dirs[1])
	t.Setenv("HOME", t.TempDir())
}

func mustTranscriptPath(t *testing.T, home, dir, token string) string {
	t.Helper()
	path, err := conversation.Store{Backend: e2eBackend(t), Home: home}.TranscriptPath(dir, token)
	if err != nil {
		t.Fatal(err)
	}
	return path
}

func writeMoveFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func identityWrap(target moveTarget) moveTarget { return target }

func (w *moveWorld) move(host string, wrap func(moveTarget) moveTarget) (string, error) {
	deps := newMoveDeps(clitext.NewMessages(), testLanguage(), w.st, newMoveRuns(context.Background()), moveServices{
		reserve: w.placer.reserveMoveSlot,
		sides: func(ctx context.Context, sess state.Session, destination string) (moveTarget, error) {
			target, err := w.placer.moveSidesFor(ctx, sess, destination)
			if err != nil {
				return moveTarget{}, err
			}
			return wrap(target), nil
		},
		claim: func(string) (func(), bool) { return func() {}, true },
		restart: func(sess state.Session) error {
			w.restarts = append(w.restarts, sess.Host)
			return nil
		},
		handoff: func(context.Context, string) bool { return true },
	})
	return deps.run(WithLocalOperator(w.t.Context()), moveInput(moveSessionName, host))
}

func (w *moveWorld) localSnapshot(path string) string {
	w.t.Helper()
	out, err := exec.CommandContext(w.t.Context(), "sh", "-c", moveSnapshotScript, "sh", path).CombinedOutput()
	if err != nil {
		w.t.Fatalf("snapshot %s: %v\n%s", path, err, out)
	}
	return string(out)
}

func (w *moveWorld) remoteRun() hostRunner {
	return runnerForTest(w.t, w.host)
}

func (w *moveWorld) remoteSnapshot(path string) string {
	w.t.Helper()
	out, err := capture(w.t.Context(), w.remoteRun(), "sh", "-c", moveSnapshotScript, "sh", path)
	if err != nil {
		w.t.Fatalf("snapshot %s on the host: %v", path, err)
	}
	return out
}

func (w *moveWorld) remotePresent(path string) bool {
	w.t.Helper()
	_, err := capture(w.t.Context(), w.remoteRun(), "test", "-e", path)
	return err == nil
}

func (w *moveWorld) remoteHasTranscript(token string) bool {
	w.t.Helper()
	found, err := capture(w.t.Context(), w.remoteRun(), "sh", "-c", `find "$HOME" -name "$1*" 2>/dev/null; true`, "sh", token)
	if err != nil {
		w.t.Fatalf("look for the transcript on the host: %v", err)
	}
	return strings.TrimSpace(found) != ""
}

type cutLink struct {
	sessionmove.Target

	after int64
}

func (c cutLink) Receive(ctx context.Context, in io.Reader) (string, error) {
	return c.Target.Receive(ctx, io.MultiReader(io.LimitReader(in, c.after), cutOff{}))
}

type cutOff struct{}

func (cutOff) Read([]byte) (int, error) { return 0, errLinkCut }

func cutLinkAfter(n int64) func(moveTarget) moveTarget {
	return func(target moveTarget) moveTarget {
		target.destination = cutLink{Target: target.destination, after: n}
		return target
	}
}

func TestE2EMovingASessionToTheHostAndBackKeepsItsWork(t *testing.T) {
	target := e2eTarget(t)
	w := newMoveWorld(t, target)
	local := w.startSession()
	before := w.localSnapshot(local)

	if _, err := w.move(moveInstance, identityWrap); err != nil {
		t.Fatalf("move to the host: %v", err)
	}
	onHost, _ := w.st.FindSession(moveSessionName)
	if onHost.Host != moveInstance {
		t.Fatalf("session host = %q, want %q", onHost.Host, moveInstance)
	}
	remote := onHost.Worktree
	if got := w.remoteSnapshot(remote); got != before {
		t.Fatalf("the host copy differs from the origin:\n--- origin\n%s\n--- host\n%s", before, got)
	}
	if w.remotePresent(remote + "/build/out.bin") {
		t.Fatal("ignored files must not travel to the host")
	}
	if !w.remoteHasTranscript(moveToken) {
		t.Fatal("the conversation transcript must be on the host")
	}

	if _, err := w.move(state.LocalHost, identityWrap); err != nil {
		t.Fatalf("move back: %v", err)
	}
	back, _ := w.st.FindSession(moveSessionName)
	if back.Host != "" || back.Worktree != local {
		t.Fatalf("session = host %q worktree %q, want this machine at %q", back.Host, back.Worktree, local)
	}
	if got := w.localSnapshot(local); got != before {
		t.Fatalf("the returned copy differs from the original:\n--- original\n%s\n--- returned\n%s", before, got)
	}
	if w.remotePresent(remote) {
		t.Fatal("the host copy must be removed once the session is back")
	}
	if want := []string{moveInstance, ""}; !slices.Equal(w.restarts, want) {
		t.Fatalf("restarts = %v, want %v", w.restarts, want)
	}
}

func TestE2EAnInterruptedMoveLeavesTheSessionOnItsOrigin(t *testing.T) {
	target := e2eTarget(t)
	w := newMoveWorld(t, target)
	local := w.startSession()
	before := w.localSnapshot(local)
	remote, err := w.placer.sessionDirOn(moveInstance, moveProject, moveSessionName)
	if err != nil {
		t.Fatal(err)
	}

	_, moveErr := w.move(moveInstance, cutLinkAfter(moveCutAfterBytes))
	if !errors.Is(moveErr, errMoveFailed) {
		t.Fatalf("err = %v, want errMoveFailed", moveErr)
	}
	if !strings.Contains(moveErr.Error(), string(sessionmove.StageReceive)) {
		t.Fatalf("err = %q, the message must name the step and its cause", moveErr)
	}
	kept, _ := w.st.FindSession(moveSessionName)
	if kept.Host != "" || kept.Worktree != local || kept.ResumeToken != moveToken {
		t.Fatalf("session = host %q worktree %q token %q, it must stay on its origin", kept.Host, kept.Worktree, kept.ResumeToken)
	}
	if len(w.restarts) != 0 {
		t.Fatalf("restarts = %v, nothing may restart before the destination confirms", w.restarts)
	}
	if got := w.localSnapshot(local); got != before {
		t.Fatalf("the origin changed:\n--- before\n%s\n--- after\n%s", before, got)
	}
	if w.remotePresent(remote) {
		t.Fatal("the partial destination must be emptied")
	}
}
