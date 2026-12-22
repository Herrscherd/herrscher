package host

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/runner"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func addArgs(name, ssh, hostKey string) contracts.Input {
	args := map[string]string{paramName: name, paramSSH: ssh, paramWorkspace: "/srv/work", paramAllowAll: "true"}
	if hostKey != "" {
		args[paramHostKey] = hostKey
	}
	return contracts.Input{Args: args}
}

func assertStoppedAt(t *testing.T, outcome addOutcome, failed string, code contracts.Code) {
	t.Helper()
	assertStepStates(t, outcome, failed)
	assertRefusal(t, outcome, code)
}

func assertStepStates(t *testing.T, outcome addOutcome, failed string) {
	t.Helper()
	seen := false
	for _, step := range outcome.Entries {
		switch {
		case step.Name == failed:
			seen = true
			if step.State != cli.StepFailed {
				t.Fatalf("step %s must be failed, got %+v", step.Name, outcome.Entries)
			}
		case !seen:
			if step.State != cli.StepDone {
				t.Fatalf("step %s runs before %s, it must be done, got %+v", step.Name, failed, outcome.Entries)
			}
		default:
			if step.State != cli.StepSkipped {
				t.Fatalf("step %s is after %s, it must be skipped, got %+v", step.Name, failed, outcome.Entries)
			}
		}
	}
	if !seen {
		t.Fatalf("no step named %s in %+v", failed, outcome.Entries)
	}
}

func assertRefusal(t *testing.T, outcome addOutcome, code contracts.Code) {
	t.Helper()
	if outcome.Refusal == nil || outcome.Refusal.Text == "" {
		t.Fatalf("a stopped add must carry its refusal, got %+v", outcome.Refusal)
	}
	if outcome.Refusal.Code != code.Key() {
		t.Fatalf("refusal code = %q, want %q", outcome.Refusal.Code, code.Key())
	}
}

func unreachableTarget(t *testing.T) string {
	t.Helper()
	requireSSHTools(t)
	return fmt.Sprintf("ssh://me@127.0.0.1:%d", freePort(t))
}

func TestHostAddStopsAtTheStepThatRefused(t *testing.T) {
	cases := []struct {
		name   string
		setup  func(t *testing.T) (target, hostKey string)
		failed string
		code   contracts.Code
	}{
		{
			name:   "validate",
			setup:  func(*testing.T) (string, string) { return "-oProxyCommand=x", "" },
			failed: addStepValidate,
			code:   contracts.CodeInvalidValue,
		},
		{
			name: "reach",
			setup: func(t *testing.T) (string, string) {
				t.Helper()
				return unreachableTarget(t), ""
			},
			failed: addStepReach,
			code:   contracts.CodeHealthUnreachable,
		},
		{
			name: "key",
			setup: func(t *testing.T) (string, string) {
				t.Helper()
				return startTestSSHD(t).target(t), "SHA256:not-the-host-key"
			},
			failed: addStepKey,
			code:   contracts.CodeInvalidValue,
		},
		{
			name: "provision",
			setup: func(t *testing.T) (string, string) {
				t.Helper()
				target := startTestSSHD(t).target(t)
				key, err := runner.ScanHostKey(t.Context(), target, nil)
				if err != nil {
					t.Fatal(err)
				}
				return target, key.Fingerprint
			},
			failed: addStepProvision,
			code:   contracts.CodeUnexpected,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			target, hostKey := tc.setup(t)
			st := state.NewState(filepath.Join(t.TempDir(), "state.json"))
			outcome, err := addHost(t.Context(), newHostMessages(), clitext.NewMessages(), testLanguage(), io.Discard, testRuntime(t), st, addArgs("build1", target, hostKey))
			if err == nil {
				t.Fatal("the add must stop with a refusal")
			}
			if _, ok := errors.AsType[cli.PartialError](outcome.stopped(err, clitext.NewMessages(), i18n.English, true)); !ok {
				t.Fatal("a stopped add must render its step report")
			}
			assertStoppedAt(t, outcome, tc.failed, tc.code)
		})
	}
}

func TestHostAddFailureCrossesTheSocket(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	sock := testSocketPath(t, "add.sock")
	layout := isolatedRuntimeDir(t)
	target := unreachableTarget(t)
	serveTestCommandSocket(ctx, t, layout, sock, dispatcherFunc(func(ctx context.Context, _ []string) (string, error) {
		st := state.NewState(filepath.Join(t.TempDir(), "state.json"))
		outcome, err := addHost(ctx, newHostMessages(), clitext.NewMessages(), testLanguage(), io.Discard, layout, st, addArgs("build1", target, ""))
		return "", outcome.stopped(err, clitext.NewMessages(), i18n.English, true)
	}), defaultCommandReadTimeout)

	_, handled, err := dispatchLiveCommand(ctx, newHostMessages(), layout, sock, []string{"host", "add"})
	partial, ok := errors.AsType[cli.PartialError](err)
	if !handled || !ok {
		t.Fatalf("socket returned handled=%v err=%v, want a stopped add", handled, err)
	}
	var decoded struct {
		Steps []struct {
			Step  string `json:"step"`
			State string `json:"state"`
		} `json:"steps"`
		Refusal *struct {
			Code string `json:"code"`
		} `json:"refusal"`
	}
	if decodeErr := json.Unmarshal([]byte(partial.PartialOutput()), &decoded); decodeErr != nil {
		t.Fatalf("the partial output must be the step report, got %q: %v", partial.PartialOutput(), decodeErr)
	}
	if len(decoded.Steps) != 5 || decoded.Steps[0].State != string(cli.StepDone) || decoded.Steps[1].Step != addStepReach || decoded.Steps[1].State != string(cli.StepFailed) {
		t.Fatalf("the report must show validation done and reach failed, got %+v", decoded.Steps)
	}
	if decoded.Refusal == nil || decoded.Refusal.Code != contracts.CodeHealthUnreachable.Key() {
		t.Fatalf("the report must carry the typed refusal, got %+v", decoded.Refusal)
	}
	if code := contracts.NoticeOf(err).Code; code != contracts.CodeHealthUnreachable {
		t.Fatalf("the socket must carry the typed notice, got %v", code)
	}
}

func TestHostAddStoppedInTextKeepsTheStepReport(t *testing.T) {
	reg, _ := hostRegistry(t)
	_, err := runHostVerb(t, reg, "add", map[string]string{"name": "build9", "ssh": unreachableTarget(t), "workspace": "/srv/work", "allow-all-projects": "true"})
	report, ok := errors.AsType[cli.PartialError](err)
	if !ok {
		t.Fatalf("a stopped add must carry its step report, got %v", err)
	}
	want := "- validation: done\n- reaching the host over ssh: failed\n- host key: skipped\n- provisioning: skipped\n- registration: skipped\nstopped at step: reaching the host over ssh"
	if got := report.PartialOutput(); got != want {
		t.Fatalf("text report:\n%s\nwant:\n%s", got, want)
	}
}
