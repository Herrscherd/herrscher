package host

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/sessionmove"
	"github.com/Herrscherd/herrscher/core/internal/worktree/worktreecmd"
)

type recordingRun struct {
	argv []string
}

func (r *recordingRun) Command(ctx context.Context, _ string, argv ...string) *exec.Cmd {
	r.argv = argv
	return exec.CommandContext(ctx, "true")
}

func (r *recordingRun) Describe() string { return "recording" }

const (
	moveFixtureBackend  = "backend-fixture"
	moveFixtureDir      = "/srv/work/proj/.herrscher-sessions/inst1/s1"
	moveFixtureRepo     = "/srv/work/proj"
	moveFixtureInstance = "inst1"
)

func moveFixtureRemote(run *recordingRun) sessionmove.RemoteWorktree {
	return sessionmove.RemoteWorktree{
		Run:      run,
		Bin:      "herrscher",
		Repo:     moveFixtureRepo,
		Instance: moveFixtureInstance,
		Dir:      moveFixtureDir,
		Backend:  moveFixtureBackend,
	}
}

func moveRequestOf(t *testing.T, run *recordingRun, home string) sessionmove.Request {
	t.Helper()
	if len(run.argv) < 3 || run.argv[1] != worktreecmd.FamilyName || run.argv[2] != "move" {
		t.Fatalf("the remote command is %v, want herrscher worktree move ...", run.argv)
	}
	var request sessionmove.Request
	facade := worktreeFacade(clitext.NewMessages(), i18n.English, strings.NewReader(""), io.Discard)
	facade.Move = func(_ context.Context, step worktreecmd.MoveStep) error {
		built, err := moveRequest(clitext.NewMessages(), step, home)
		request = built
		return err
	}
	if err := facade.Run(t.Context(), run.argv[2:]); err != nil {
		t.Fatalf("the real worktree facade refused the command %v: %v", run.argv, err)
	}
	return request
}

type remoteStep struct {
	name    string
	op      sessionmove.Op
	backend string
	token   string
	profile string
	target  string
	copy    string
	apply   bool
	call    func(context.Context, sessionmove.RemoteWorktree) error
}

func remoteSteps(manifest sessionmove.Manifest) []remoteStep {
	return []remoteStep{
		{name: "capture", op: sessionmove.OpCapture, call: func(ctx context.Context, r sessionmove.RemoteWorktree) error {
			_, err := r.Capture(ctx, io.Discard)
			return err
		}},
		{name: "receive", op: sessionmove.OpReceive, call: func(ctx context.Context, r sessionmove.RemoteWorktree) error {
			_, err := r.Receive(ctx, strings.NewReader(""))
			return err
		}},
		{name: "apply", op: sessionmove.OpApply, apply: true, call: func(ctx context.Context, r sessionmove.RemoteWorktree) error {
			return r.Apply(ctx, manifest)
		}},
		{name: "discard", op: sessionmove.OpDiscard, call: func(ctx context.Context, r sessionmove.RemoteWorktree) error {
			return r.Discard(ctx)
		}},
		{name: "transcript", op: sessionmove.OpTranscript, backend: moveFixtureBackend, token: "tok-transcript", call: func(ctx context.Context, r sessionmove.RemoteWorktree) error {
			stream, err := r.Transcript(ctx, "tok-transcript")
			if err != nil {
				return err
			}
			return stream.Close()
		}},
		{name: "deposit", op: sessionmove.OpDeposit, backend: moveFixtureBackend, token: "tok-deposit", call: func(ctx context.Context, r sessionmove.RemoteWorktree) error {
			return r.Deposit(ctx, "tok-deposit", strings.NewReader(""))
		}},
		{name: "account", op: sessionmove.OpAccount, backend: moveFixtureBackend, profile: "pro-account", call: func(ctx context.Context, r sessionmove.RemoteWorktree) error {
			return r.CheckProfile(ctx, "pro-account")
		}},
		{name: "carry", op: sessionmove.OpCarry, backend: moveFixtureBackend, token: "tok-carry", profile: "from-profile", target: "to-profile", copy: "copy-carry", call: func(ctx context.Context, r sessionmove.RemoteWorktree) error {
			_, err := r.CarryProfile(ctx, "from-profile", "to-profile", "tok-carry", "copy-carry")
			return err
		}},
		{name: "uncarry", op: sessionmove.OpUncarry, backend: moveFixtureBackend, token: "tok-uncarry", target: "to-profile", call: func(ctx context.Context, r sessionmove.RemoteWorktree) error {
			return r.UncarryProfile(ctx, "to-profile", "tok-uncarry")
		}},
	}
}

func TestEveryRemoteStepReachesItsRequestFieldThroughTheRealParser(t *testing.T) {
	manifest := sessionmove.Manifest{Branch: "b", Head: "h", Snapshot: "s", Index: "i", Digest: "d"}
	for _, step := range remoteSteps(manifest) {
		t.Run(step.name, func(t *testing.T) {
			run := &recordingRun{}
			if err := step.call(t.Context(), moveFixtureRemote(run)); err != nil {
				t.Logf("the transport answer is not the point here, the argv is: %v", err)
			}
			assertStepRequest(t, step, moveRequestOf(t, run, "/home/fixture"), manifest)
		})
	}
}

func assertStepRequest(t *testing.T, step remoteStep, req sessionmove.Request, manifest sessionmove.Manifest) {
	t.Helper()
	if req.Op != step.op {
		t.Fatalf("op = %q, want %q", req.Op, step.op)
	}
	if req.Dir != moveFixtureDir || req.Backend != step.backend {
		t.Fatalf("dir %q backend %q, want %q %q", req.Dir, req.Backend, moveFixtureDir, step.backend)
	}
	if req.Token != step.token || req.Profile != step.profile || req.Target != step.target || req.Copy != step.copy {
		t.Fatalf("token %q profile %q target %q copy %q, want %q %q %q %q", req.Token, req.Profile, req.Target, req.Copy, step.token, step.profile, step.target, step.copy)
	}
	if step.apply {
		assertSameManifest(t, req.Want, manifest)
	}
}

func assertSameManifest(t *testing.T, got, want sessionmove.Manifest) {
	t.Helper()
	gotJSON, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	wantJSON, err := json.Marshal(want)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(gotJSON, wantJSON) {
		t.Fatalf("manifest = %s, want %s", gotJSON, wantJSON)
	}
}

func TestAHostileProfileNameIsRefusedBeforeAnyAccountFileIsTouched(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	cases := []struct {
		name string
		call func(context.Context, sessionmove.RemoteWorktree) error
	}{
		{name: "account with a parent path", call: func(ctx context.Context, r sessionmove.RemoteWorktree) error {
			return r.CheckProfile(ctx, "../x")
		}},
		{name: "account with a nested path", call: func(ctx context.Context, r sessionmove.RemoteWorktree) error {
			return r.CheckProfile(ctx, "a/b")
		}},
		{name: "carry from a parent path", call: func(ctx context.Context, r sessionmove.RemoteWorktree) error {
			_, err := r.CarryProfile(ctx, "../x", "pro", "tok", "copy-tok")
			return err
		}},
		{name: "carry to a nested path", call: func(ctx context.Context, r sessionmove.RemoteWorktree) error {
			_, err := r.CarryProfile(ctx, "pro", "a/b", "tok", "copy-tok")
			return err
		}},
		{name: "uncarry from a parent path", call: func(ctx context.Context, r sessionmove.RemoteWorktree) error {
			return r.UncarryProfile(ctx, "../x", "tok")
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			run := &recordingRun{}
			if err := tc.call(t.Context(), moveFixtureRemote(run)); err != nil {
				t.Logf("the transport answer is not the point here, the argv is: %v", err)
			}
			assertRefusedBeforeTouchingHome(t, moveRequestOf(t, run, home), home)
		})
	}
}

func assertRefusedBeforeTouchingHome(t *testing.T, req sessionmove.Request, home string) {
	t.Helper()
	var out strings.Builder
	err := sessionmove.Serve(t.Context(), req, strings.NewReader(""), &out, io.Discard)
	if !errors.Is(err, sessionmove.ErrProfileUnavailable) {
		t.Fatalf("serve err = %v, want ErrProfileUnavailable", err)
	}
	if out.Len() != 0 {
		t.Fatalf("a refused profile must not return a conversation: %q", out.String())
	}
	entries := 0
	if walkErr := filepath.WalkDir(home, func(string, os.DirEntry, error) error {
		entries++
		return nil
	}); walkErr != nil {
		t.Fatal(walkErr)
	}
	if entries != 1 {
		t.Fatalf("the home holds %d entries after a refused profile, want only the home itself", entries)
	}
}
