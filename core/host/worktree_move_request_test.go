package host

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/sessionmove"
)

type recordingRun struct {
	argv []string
}

func (r *recordingRun) Command(_ context.Context, _ string, argv ...string) *exec.Cmd {
	r.argv = argv
	return exec.Command("true")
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

func parseMoveArgv(t *testing.T, argv []string) contracts.Input {
	t.Helper()
	if len(argv) < 3 || argv[1] != "worktree" || argv[2] != worktreeSubMove {
		t.Fatalf("the remote command is %v, want herrscher worktree move ...", argv)
	}
	input, err := parseWorktree(clitext.NewMessages(), worktreeSubMove, argv[3:])
	if err != nil {
		t.Fatalf("the real worktree move parser refused the command %v: %v", argv, err)
	}
	return input
}

func moveRequestOf(t *testing.T, run *recordingRun, home string) sessionmove.Request {
	t.Helper()
	req, err := worktreeMoveRequest(&hostMessages{}, parseMoveArgv(t, run.argv), home)
	if err != nil {
		t.Fatalf("building the request from %v: %v", run.argv, err)
	}
	return req
}

func TestEveryRemoteStepReachesItsRequestFieldThroughTheRealParser(t *testing.T) {
	manifest := sessionmove.Manifest{Branch: "b", Head: "h", Snapshot: "s", Index: "i", Digest: "d"}
	manifestJSON, err := json.Marshal(manifest)
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name    string
		op      sessionmove.Op
		call    func(context.Context, sessionmove.RemoteWorktree) error
		backend string
		token   string
		profile string
		target  string
		copy    string
		apply   bool
	}{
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
			if err == nil {
				return stream.Close()
			}
			return err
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
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			run := &recordingRun{}
			_ = tc.call(t.Context(), moveFixtureRemote(run))
			req := moveRequestOf(t, run, "/home/fixture")

			if req.Op != tc.op {
				t.Fatalf("op = %q, want %q", req.Op, tc.op)
			}
			if req.Dir != moveFixtureDir || req.Backend != tc.backend {
				t.Fatalf("dir %q backend %q, want %q %q", req.Dir, req.Backend, moveFixtureDir, tc.backend)
			}
			if req.Token != tc.token || req.Profile != tc.profile || req.Target != tc.target || req.Copy != tc.copy {
				t.Fatalf("token %q profile %q target %q copy %q, want %q %q %q %q", req.Token, req.Profile, req.Target, req.Copy, tc.token, tc.profile, tc.target, tc.copy)
			}
			if tc.apply {
				got, err := json.Marshal(req.Want)
				if err != nil {
					t.Fatal(err)
				}
				if string(got) != string(manifestJSON) {
					t.Fatalf("manifest = %s, want %s", got, manifestJSON)
				}
			}
		})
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
			_ = tc.call(t.Context(), moveFixtureRemote(run))
			req := moveRequestOf(t, run, home)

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
		})
	}
}
