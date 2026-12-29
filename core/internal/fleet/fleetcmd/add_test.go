package fleetcmd

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/fleet"
	"github.com/Herrscherd/herrscher/core/internal/runner"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

type stepReport struct {
	Registered bool `json:"registered"`
	Steps      []struct {
		Step  string `json:"step"`
		State string `json:"state"`
	} `json:"steps"`
	Refusal *struct {
		Code string `json:"code"`
		Text string `json:"text"`
	} `json:"refusal"`
}

func (r rig) addStopped(ctx context.Context, t *testing.T, args map[string]string) (stepReport, error) {
	t.Helper()
	_, err := r.in(ctx, t, i18n.English, "add", args, true)
	partial, ok := errors.AsType[cli.PartialError](err)
	if !ok {
		t.Fatalf("a stopped add must carry its step report, got %v", err)
	}
	var report stepReport
	if decodeErr := json.Unmarshal([]byte(partial.PartialOutput()), &report); decodeErr != nil {
		t.Fatalf("the step report must be JSON, got %q: %v", partial.PartialOutput(), decodeErr)
	}
	if report.Refusal == nil || report.Refusal.Text == "" {
		t.Fatalf("a stopped add must carry its refusal, got %+v", report)
	}
	return report, err
}

func requireStoppedAt(t *testing.T, report stepReport, failed fleet.Step) {
	t.Helper()
	order := []fleet.Step{fleet.StepValidate, fleet.StepReach, fleet.StepKey, fleet.StepKnownHosts, fleet.StepProvision, fleet.StepRegister}
	stopped := slices.Index(order, failed)
	if len(report.Steps) != len(order) {
		t.Fatalf("the report must list every step, got %+v", report.Steps)
	}
	for index, step := range report.Steps {
		want := cli.StepDone
		switch {
		case index == stopped:
			want = cli.StepFailed
		case index > stopped:
			want = cli.StepSkipped
		}
		if step.Step != string(order[index]) || step.State != string(want) {
			t.Fatalf("step %d must be %s %s, got %+v", index, order[index], want, report.Steps)
		}
	}
}

func unwritable(string, []byte, os.FileMode) error { return errors.New("no space left on device") }

func TestAddAnswersTheCodeOfTheStepThatRefused(t *testing.T) {
	reachable := link{run: obeying}
	cases := map[string]struct {
		connect fleet.Connector
		args    map[string]string
		step    fleet.Step
		code    contracts.Code
	}{
		"target":         {reachable, adding(paramSSH, "-oProxyCommand=x"), fleet.StepValidate, contracts.CodeInvalidValue},
		"no target":      {reachable, adding(paramSSH, ""), fleet.StepValidate, contracts.CodeSettingMissing},
		"workspace":      {reachable, adding(paramWorkspace, "work"), fleet.StepValidate, contracts.CodeInvalidValue},
		"unreachable":    {link{scan: errors.New("connection refused")}, adding(), fleet.StepReach, contracts.CodeHealthUnreachable},
		"other key":      {reachable, adding(paramHostKey, "SHA256:other"), fleet.StepKey, contracts.CodeHostKeyMismatch},
		"key format":     {reachable, adding(paramHostKey, "not-a-fingerprint"), fleet.StepKey, contracts.CodeInvalidValue},
		"not executable": {link{run: refusing}, adding(paramHostKey, pinnedKey), fleet.StepProvision, contracts.CodeHostProvisionFailed},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			report, err := newRig(t, tc.connect).addStopped(t.Context(), t, tc.args)
			requireStoppedAt(t, report, tc.step)
			requireCode(t, err, tc.code)
			if report.Refusal.Code != tc.code.Key() {
				t.Fatalf("the report answers %s, want %s", report.Refusal.Code, tc.code.Key())
			}
		})
	}
}

func TestAddAnswersAPinThatCannotBeStored(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "known_hosts"), []byte("not a directory"), 0o600); err != nil {
		t.Fatal(err)
	}
	r := newRigOn(t, state.NewState(filepath.Join(dir, "state.json")), link{run: obeying})
	report, err := r.addStopped(t.Context(), t, adding(paramHostKey, pinnedKey))
	requireStoppedAt(t, report, fleet.StepKnownHosts)
	requireCode(t, err, contracts.CodeHostKeyStoreFailed)
}

func TestAddAnswersARecordThatCannotBeSaved(t *testing.T) {
	r := newRigOn(t, state.NewStateWith(filepath.Join(t.TempDir(), "state.json"), unwritable), link{run: obeying})
	report, err := r.addStopped(t.Context(), t, adding(paramHostKey, pinnedKey))
	requireStoppedAt(t, report, fleet.StepRegister)
	requireCode(t, err, contracts.CodeHostRegisterFailed)
}

func TestAddAnswersANameAlreadyTaken(t *testing.T) {
	report, err := newRig(t, link{run: obeying}, openHost(hostName)).addStopped(t.Context(), t, adding())
	requireStoppedAt(t, report, fleet.StepValidate)
	requireCode(t, err, contracts.CodeHostExists)
}

func TestAddRefusesTheNameOfThisMachine(t *testing.T) {
	_, err := newRig(t, link{run: obeying}).run(t, "add", adding(paramName, "local"))
	if err == nil || !strings.Contains(err.Error(), "local") {
		t.Fatalf("the refusal must name local, got %v", err)
	}
}

func TestAddStoppedInTextKeepsTheStepReport(t *testing.T) {
	_, err := newRig(t, link{scan: errors.New("connection refused")}).run(t, "add", adding())
	partial, ok := errors.AsType[cli.PartialError](err)
	if !ok {
		t.Fatalf("a stopped add must carry its step report, got %v", err)
	}
	want := "- validation: done\n- reaching the host over ssh: failed\n- host key: skipped\n- known_hosts file: skipped\n- provisioning: skipped\n- registration: skipped\nstopped at step: reaching the host over ssh"
	if got := partial.PartialOutput(); got != want {
		t.Fatalf("the report reads:\n%s\nwant:\n%s", got, want)
	}
}

func TestAddCancelledByItsCallerSaysWhereItStopped(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	report, err := newRig(t, link{run: obeying}).addStopped(ctx, t, adding())
	requireCode(t, err, contracts.CodeUnexpected)
	if text := report.Refusal.Text; !strings.Contains(text, "was cancelled") || !strings.Contains(text, reachLabel) {
		t.Fatalf("a cancelled add must say so and name its step, got %q", text)
	}
}

func TestAddPastItsBoundNamesTheLimitAndTheStep(t *testing.T) {
	ctx, cancel := context.WithDeadline(t.Context(), time.Now().Add(-time.Second))
	defer cancel()
	r := newRig(t, link{run: obeying})
	report, err := r.addStopped(ctx, t, adding())
	requireCode(t, err, contracts.CodeHealthUnreachable)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("the refusal must keep its deadline, got %v", err)
	}
	text := report.Refusal.Text
	for _, want := range []string{"ran past its", commands{Needs: r.needs}.addLimit().String(), reachLabel} {
		if !strings.Contains(text, want) {
			t.Fatalf("the refusal must contain %q, got %q", want, text)
		}
	}
	if strings.Contains(text, "provision") {
		t.Fatalf("a deadline while reaching the host must not blame provisioning, got %q", text)
	}
}

func TestAddWithoutAKeyPresentsItAndRegistersNothing(t *testing.T) {
	r := newRig(t, link{run: obeying})
	if text := r.must(t, "add", adding()); !strings.Contains(text, pinnedKey) {
		t.Fatalf("the key to confirm must be shown, got %q", text)
	}
	if len(r.store.SnapshotHosts()) != 0 {
		t.Fatal("a host whose key is not confirmed must not be registered")
	}
	var report stepReport
	r.json(t, "add", adding(), &report)
	states := make([]string, 0, len(report.Steps))
	for _, step := range report.Steps {
		states = append(states, step.State)
	}
	if want := []string{"done", "done", "done", "skipped", "skipped", "skipped"}; report.Registered || !slices.Equal(states, want) {
		t.Fatalf("the report must say what is left to do, got %+v", report)
	}
}

func TestAddWithItsKeyRegistersTheHost(t *testing.T) {
	r := newRig(t, link{run: obeying})
	want := "registered build1 (me@build1, linux/amd64, herrscher abc1234)"
	if text := r.must(t, "add", adding(paramHostKey, pinnedKey, paramMaxSessions, "3")); text != want {
		t.Fatalf("add answered %q, want %q", text, want)
	}
	if host, ok := r.store.FindHost(hostName); !ok || host.MaxSessions != 3 || !host.AllProjects {
		t.Fatalf("the host must be registered with its settings, got %+v", host)
	}
}

func TestARefusedKeyNamesOnlyWhatIsWrong(t *testing.T) {
	cases := map[string]struct {
		cause error
		code  contracts.Code
		args  []string
	}{
		"too short":  {fmt.Errorf("%w: 2048 bits", runner.ErrRSAKeyTooShort), contracts.CodeHostKeyWeak, []string{"Host"}},
		"mismatch":   {fleet.ErrKeyMismatch, contracts.CodeHostKeyMismatch, []string{"Host"}},
		"bad format": {fleet.ErrKeyFormat, contracts.CodeInvalidValue, []string{"Field", "Value"}},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			err := refusedKey(tc.cause, contracts.Text("Host", hostName), command.Input{Args: named(paramHostKey, "abc")})
			notice := requireCode(t, err, tc.code)
			names := make([]string, 0, len(notice.Args))
			for _, arg := range notice.Args {
				names = append(names, arg.Name())
			}
			if !slices.Equal(names, tc.args) {
				t.Fatalf("the notice carries %v, want %v", names, tc.args)
			}
		})
	}
}

func TestAKeyThatCannotBeReadIsNotAKeyRefusal(t *testing.T) {
	cause := fmt.Errorf("%w: boom", runner.ErrHostKeyUnreadable)
	err := refusedKey(cause, contracts.Text("Host", hostName), command.Input{})
	if _, told := errors.AsType[contracts.NoticeError](err); told || !errors.Is(err, cause) {
		t.Fatalf("a key that could not be read must surface its own cause, got %v", err)
	}
}

func TestAFailedCleanupIsToldWithTheRefusalItFollows(t *testing.T) {
	left := &fleet.UncleanError{Cause: &fleet.ExistsError{Name: hostName}, Cleanup: errors.New("permission denied")}
	err := refusedAdd(left, newAddOutcome(hostName, hostTarget), command.Input{})
	requireCode(t, err, contracts.CodeHostExists)
	text := cli.Localize(clitext.NewMessages(), err, i18n.English).Error()
	if !strings.Contains(text, "the cleanup failed as well") || !strings.Contains(text, "permission denied") {
		t.Fatalf("a failed cleanup must be told, got %q", text)
	}
}
