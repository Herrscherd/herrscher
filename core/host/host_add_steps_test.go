package host

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/runner"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func addArgs(ssh, hostKey string) contracts.Input {
	args := map[string]string{paramName: "build1", paramSSH: ssh, paramWorkspace: "/srv/work", paramAllowAll: "true"}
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
		name           string
		setup          func(t *testing.T) (target, hostKey string)
		blockKnownHost bool
		failed         string
		code           contracts.Code
	}{
		{
			name:   "validate",
			setup:  func(*testing.T) (string, string) { return "-oProxyCommand=x", "" },
			failed: addStepValidate,
			code:   contracts.CodeInvalidValue,
		},
		{
			name:   "validate without ssh target",
			setup:  func(*testing.T) (string, string) { return "", "" },
			failed: addStepValidate,
			code:   contracts.CodeSettingMissing,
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
			code:   contracts.CodeHostKeyMismatch,
		},
		{
			name: "key-format",
			setup: func(t *testing.T) (string, string) {
				t.Helper()
				return startTestSSHD(t).target(t), "not-a-fingerprint"
			},
			failed: addStepKey,
			code:   contracts.CodeInvalidValue,
		},
		{
			name: "known-hosts",
			setup: func(t *testing.T) (string, string) {
				t.Helper()
				return matchingTarget(t, startTestSSHD(t))
			},
			blockKnownHost: true,
			failed:         addStepKnownHosts,
			code:           contracts.CodeHostKeyStoreFailed,
		},
		{
			name: "provision",
			setup: func(t *testing.T) (string, string) {
				t.Helper()
				return matchingTarget(t, startTestSSHD(t))
			},
			failed: addStepProvision,
			code:   contracts.CodeHostProvisionFailed,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			target, hostKey := tc.setup(t)
			statePath := filepath.Join(t.TempDir(), "state.json")
			if tc.blockKnownHost {
				blockKnownHostsDir(t, statePath)
			}
			st := state.NewState(statePath)
			outcome, err := addHost(t.Context(), newHostMessages(), clitext.NewMessages(), testLanguage(), io.Discard, testRuntime(t), st, addArgs(target, hostKey))
			if err == nil {
				t.Fatal("the add must stop with a refusal")
			}
			if _, ok := errors.AsType[cli.PartialError](outcome.stopped(err, clitext.NewMessages(), i18n.English, true)); !ok {
				t.Fatal("a stopped add must render its step report")
			}
			assertStoppedAt(t, outcome, tc.failed, tc.code)
			if _, statErr := os.Stat(st.KnownHostsFile("build1")); statErr == nil {
				t.Fatal("a refused add must leave no pinned key behind")
			}
		})
	}
}

func matchingTarget(t *testing.T, server *testSSHD) (string, string) {
	t.Helper()
	target := server.target(t)
	key, err := runner.ScanHostKey(t.Context(), target, nil)
	if err != nil {
		t.Fatal(err)
	}
	return target, key.Fingerprint
}

func blockKnownHostsDir(t *testing.T, statePath string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(filepath.Dir(statePath), "known_hosts"), []byte("not a directory"), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestHostAddRefusesAHostThatExists(t *testing.T) {
	st := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	if err := st.AddHost(state.Host{Name: "build1", SSH: "me@build1", Workspace: "/srv/work"}); err != nil {
		t.Fatal(err)
	}
	outcome, err := addHost(t.Context(), newHostMessages(), clitext.NewMessages(), testLanguage(), io.Discard, testRuntime(t), st, addArgs("me@build1", ""))
	if err == nil {
		t.Fatal("adding a host that exists must stop with a refusal")
	}
	if _, ok := errors.AsType[cli.PartialError](outcome.stopped(err, clitext.NewMessages(), i18n.English, true)); !ok {
		t.Fatalf("a refusal must stop the steps as a partial error, got %v", err)
	}
	assertStoppedAt(t, outcome, addStepValidate, contracts.CodeHostExists)
}

func TestRegisterAddedRecordsTheHost(t *testing.T) {
	st := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	pin := st.KnownHostsFile("build1")
	if err := registerAdded(st, state.Host{Name: "build1", SSH: "me@build1", KnownHosts: pin}, pin); err != nil {
		t.Fatalf("registering a new host: %v", err)
	}
	if _, ok := st.FindHost("build1"); !ok {
		t.Fatal("the registered host must be in the state")
	}
}

func TestRegisterAddedRemovesThePinWhenTheRegistryCannotSave(t *testing.T) {
	st := state.NewStateWith(filepath.Join(t.TempDir(), "state.json"), func(string, []byte, os.FileMode) error {
		return errors.New("no space left on device")
	})
	pin := st.KnownHostsFile("build1")
	if err := os.MkdirAll(filepath.Dir(pin), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(pin, []byte("pinned\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	err := registerAdded(st, state.Host{Name: "build1", SSH: "me@build1", KnownHosts: pin}, pin)
	if code := contracts.NoticeOf(err).Code; code != contracts.CodeHostRegisterFailed {
		t.Fatalf("code = %v, want %v (err: %v)", code, contracts.CodeHostRegisterFailed, err)
	}
	if _, statErr := os.Stat(pin); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("the pinned key of an unregistered host must be removed, stat: %v", statErr)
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
		outcome, err := addHost(ctx, newHostMessages(), clitext.NewMessages(), testLanguage(), io.Discard, layout, st, addArgs(target, ""))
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
	if len(decoded.Steps) != 6 || decoded.Steps[0].State != string(cli.StepDone) || decoded.Steps[1].Step != addStepReach || decoded.Steps[1].State != string(cli.StepFailed) {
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
	want := "- validation: done\n- reaching the host over ssh: failed\n- host key: skipped\n- known_hosts file: skipped\n- provisioning: skipped\n- registration: skipped\nstopped at step: reaching the host over ssh"
	if got := report.PartialOutput(); got != want {
		t.Fatalf("text report:\n%s\nwant:\n%s", got, want)
	}
}

func TestHostAddLeavesTheRegisteredHostsPinAlone(t *testing.T) {
	st := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	if err := st.AddHost(state.Host{AllProjects: true, Name: "build1", SSH: "me@first", Workspace: "/srv/work"}); err != nil {
		t.Fatal(err)
	}
	final := st.KnownHostsFile("build1")
	if err := os.MkdirAll(filepath.Dir(final), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(final, []byte("first pin\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	outcome, err := addHost(t.Context(), newHostMessages(), clitext.NewMessages(), testLanguage(), io.Discard, testRuntime(t), st, addArgs("me@second", ""))
	if err == nil {
		t.Fatal("a second add of a taken name must stop with a refusal")
	}
	if _, ok := errors.AsType[cli.PartialError](outcome.stopped(err, clitext.NewMessages(), i18n.English, true)); !ok {
		t.Fatalf("a refusal must stop the steps as a partial error, got %v", err)
	}
	assertStoppedAt(t, outcome, addStepValidate, contracts.CodeHostExists)
	data, readErr := os.ReadFile(final)
	if readErr != nil || string(data) != "first pin\n" {
		t.Fatalf("the registered host's pin must survive a refused add, got %q (%v)", data, readErr)
	}
	if kept, _ := st.FindHost("build1"); kept.SSH != "me@first" {
		t.Fatalf("the refused add must not touch the record, got %+v", kept)
	}
}

func TestHostAddRunAnswersAFailureAsTheStepReportWhenJSONIsAsked(t *testing.T) {
	st := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	family := hostFamily{messages: newHostMessages(), cliMessages: clitext.NewMessages(), lang: testLanguage(), warn: io.Discard, store: st, layout: testRuntime(t)}
	input := addArgs(unreachableTarget(t), "")
	input.JSON = true
	_, err := family.addRun(t.Context(), input)
	partial, ok := errors.AsType[cli.PartialError](err)
	if !ok {
		t.Fatalf("a refused add asked as JSON must carry the step report, got %v", err)
	}
	var decoded struct {
		Steps []struct {
			Step  string `json:"step"`
			State string `json:"state"`
		} `json:"steps"`
	}
	if decodeErr := json.Unmarshal([]byte(partial.PartialOutput()), &decoded); decodeErr != nil {
		t.Fatalf("the partial output must be JSON, got %q: %v", partial.PartialOutput(), decodeErr)
	}
	if len(decoded.Steps) != 6 || decoded.Steps[1].Step != addStepReach || decoded.Steps[1].State != string(cli.StepFailed) {
		t.Fatalf("the report must show reach failed, got %+v", decoded.Steps)
	}
}
