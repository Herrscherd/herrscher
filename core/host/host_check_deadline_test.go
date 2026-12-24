package host

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os/exec"
	"strings"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/fleet"
	"github.com/Herrscherd/herrscher/core/internal/runner"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const (
	checkTestStall    = 50 * time.Millisecond
	checkTestKeyRound = 500 * time.Millisecond
	checkTestRound    = 20 * time.Second
	checkTestSafety   = 30 * time.Second
	checkStallFor     = "60"
	checkTestPath     = "/srv/herrscher"
	checkTestBin      = "/srv/herrscher/bin/herrscher"
	checkTestSSH      = "build1.example"
	checkTestPinned   = "SHA256:pinned"
)

type checkStallRunner struct {
	stalls  func(argv []string) bool
	refuses func(argv []string) bool
}

func (r checkStallRunner) Command(ctx context.Context, _ string, argv ...string) *exec.Cmd {
	switch {
	case matchesArgv(r.stalls, argv):
		return exec.CommandContext(ctx, "sleep", checkStallFor)
	case matchesArgv(r.refuses, argv):
		return exec.CommandContext(ctx, "false")
	}
	return exec.CommandContext(ctx, valueTrue)
}

func (r checkStallRunner) Copy(ctx context.Context, _, _ string) *exec.Cmd {
	return exec.CommandContext(ctx, valueTrue)
}

func (checkStallRunner) Describe() string { return "fake" }

func matchesArgv(pred func(argv []string) bool, argv []string) bool {
	return pred != nil && pred(argv)
}

func argvStarts(first string) func(argv []string) bool {
	return func(argv []string) bool {
		return len(argv) > 0 && argv[0] == first
	}
}

func argvIsOneOf(names ...string) func(argv []string) bool {
	return func(argv []string) bool {
		if len(argv) == 0 {
			return false
		}
		for _, name := range names {
			if argv[0] == name {
				return true
			}
		}
		return false
	}
}

type checkOutcome struct {
	text    string
	elapsed time.Duration
	host    fleet.Host
	err     error
}

func runCheck(t *testing.T, run checkStallRunner, rounds checkRounds, lang i18n.Language, spec fleet.Host, asJSON bool) checkOutcome {
	t.Helper()
	const name = "build1"
	st := state.NewState(t.TempDir() + "/s.json")
	spec.Name = name
	if err := st.AddHost(spec); err != nil {
		t.Fatal(err)
	}
	open := func(*clitext.Messages, languageSource, io.Writer, RuntimeLayout, *runner.SSHVersion, fleet.Host) (hostRunner, error) {
		return run, nil
	}
	plan := checkPlan{open: open, rounds: rounds}
	ctx, cancel := context.WithTimeout(t.Context(), checkTestSafety)
	defer cancel()

	started := time.Now()
	rep, err := checkRegisteredHost(ctx, plan, clitext.NewMessages(), fixedLanguageSource(lang), io.Discard, RuntimeLayout{}, runner.NewSSHVersion(), st, contracts.Input{Args: map[string]string{paramName: name}})
	var text string
	if err == nil {
		text, err = cli.Render(clitext.NewMessages(), contracts.DataResult(&rep), nil, asJSON, lang)
	}
	elapsed := time.Since(started)
	host, _ := st.FindHost(name)
	return checkOutcome{text: text, elapsed: elapsed, host: host, err: err}
}

type langCase struct {
	name string
	lang i18n.Language
	want string
}

func timeoutLangs() []langCase {
	return []langCase{
		{name: "fr", lang: i18n.French, want: "délai dépassé"},
		{name: "en", lang: i18n.English, want: "timed out"},
	}
}

func TestHostCheckReachStepStopsAtItsRound(t *testing.T) {
	for _, tc := range timeoutLangs() {
		t.Run(tc.name, func(t *testing.T) {
			rounds := checkRounds{version: checkTestRound, reach: checkTestStall, probe: checkTestRound}
			spec := fleet.Host{Bin: checkTestBin, Workspace: checkTestPath}
			out := runCheck(t, checkStallRunner{stalls: argvStarts(valueTrue)}, rounds, tc.lang, spec, false)
			assertStoppedByRound(t, out)
			assertLocalizedTimeout(t, out.text, tc.want)
			assertSummaryLines(t, out.text, tc.lang, clitext.HostUnknown, clitext.HostUnknown, clitext.HostUnknown)
			assertNoReadingsRecorded(t, out.host, false)
		})
	}
}

func TestHostCheckBlockedStepIsUnknownWhileOthersAnswer(t *testing.T) {
	for _, tc := range timeoutLangs() {
		t.Run(tc.name, func(t *testing.T) {
			rounds := checkRounds{version: checkTestRound, reach: checkTestStall, probe: checkTestRound}
			spec := fleet.Host{Bin: checkTestBin, Workspace: checkTestPath}
			out := runCheck(t, checkStallRunner{stalls: argvStarts(checkTestBin)}, rounds, tc.lang, spec, false)
			assertStoppedByRound(t, out)
			assertLocalizedTimeout(t, out.text, tc.want)
			assertSummaryLines(t, out.text, tc.lang, clitext.HostUnknown, clitext.HostYes, clitext.HostYes)
		})
	}
}

func TestHostCheckRefusedStepsAreAbsences(t *testing.T) {
	for _, tc := range timeoutLangs() {
		t.Run(tc.name, func(t *testing.T) {
			rounds := checkRounds{version: checkTestRound, reach: checkTestRound, probe: checkTestRound}
			spec := fleet.Host{Bin: checkTestBin, Workspace: checkTestPath}
			run := checkStallRunner{refuses: argvIsOneOf(checkTestBin, "test")}
			out := runCheck(t, run, rounds, tc.lang, spec, false)
			if out.err != nil {
				t.Fatalf("check against refusing steps answered %v, want a report", out.err)
			}
			if strings.Contains(out.text, renderedNote(t, tc.lang, clitext.HostFaultTimedOut, nil)) {
				t.Fatalf("refusals reported a timeout: %q", out.text)
			}
			assertSummaryLines(t, out.text, tc.lang, clitext.HostAbsent, clitext.HostNo, clitext.HostYes)
		})
	}
}

func TestHostCheckJSONLeavesAnUnknownStateUnanswered(t *testing.T) {
	rounds := checkRounds{version: checkTestRound, reach: checkTestStall, probe: checkTestRound}
	spec := fleet.Host{Bin: checkTestBin, Workspace: checkTestPath}
	out := runCheck(t, checkStallRunner{stalls: argvStarts(valueTrue)}, rounds, i18n.English, spec, true)
	var report map[string]any
	if err := json.Unmarshal([]byte(out.text), &report); err != nil {
		t.Fatalf("json report %q: %v", out.text, err)
	}
	for _, field := range []string{"herrscher", "workspace", "git"} {
		if _, ok := report[field]; ok {
			t.Fatalf("json reports %s although its state is unknown: %v", field, report)
		}
	}
	if got := fmt.Sprint(report["unknown"]); got != "[herrscher workspace git]" {
		t.Fatalf("json unknown = %s, want the three checks", got)
	}
}

func TestHostCheckProbeStepStopsAtItsRound(t *testing.T) {
	for _, tc := range timeoutLangs() {
		t.Run(tc.name, func(t *testing.T) {
			fakeSSH(t, "exec sleep "+checkStallFor)
			rounds := checkRounds{version: checkTestRound, reach: checkTestRound, probe: checkTestStall}
			spec := fleet.Host{SSH: checkTestSSH, HostKey: checkTestPinned}
			out := runCheck(t, checkStallRunner{stalls: argvStarts("sh")}, rounds, tc.lang, spec, false)
			if out.err != nil {
				t.Fatalf("check with a stalled probe answered %v, want a report", out.err)
			}
			if out.elapsed >= checkTestSafety {
				t.Fatalf("probe step ran %v, want it stopped by its round", out.elapsed)
			}
			if !flagTrue(out.host.Reachable) {
				t.Fatal("the reach step succeeded, the host must be recorded reachable")
			}
			if out.host.Load != nil || out.host.Cores != 0 || out.host.MemoryBytes != 0 {
				t.Fatalf("probe recorded readings at the deadline: load=%v cores=%d memory=%d", out.host.Load, out.host.Cores, out.host.MemoryBytes)
			}
			assertLocalizedTimeout(t, out.text, tc.want)
		})
	}
}

func TestHostKeyScanStopsAtItsRoundLocalized(t *testing.T) {
	for _, tc := range timeoutLangs() {
		t.Run(tc.name, func(t *testing.T) {
			host, probe := runKeyScanUnderRound(t, tc.lang)
			assertLocalizedTimeout(t, strings.Join(probe.notes, "\n"), tc.want)
			if host.HostKey != checkTestPinned || host.KeyChanged != "" || probe.scanned != "" {
				t.Fatalf("key scan at the deadline changed the pin: pinned=%q changed=%q scanned=%q", host.HostKey, host.KeyChanged, probe.scanned)
			}
		})
	}
}

func runKeyScanUnderRound(t *testing.T, lang i18n.Language) (fleet.Host, hostProbe) {
	t.Helper()
	fakeSSH(t, "exec sleep "+checkStallFor)
	host := fleet.Host{Name: "build1", SSH: checkTestSSH, HostKey: checkTestPinned}
	ctx, cancel := context.WithTimeout(t.Context(), checkTestKeyRound)
	defer cancel()
	probe := probeHost(ctx, clitext.NewMessages(), lang, runner.NewSSHVersion(), host, nil, true, 0)
	if err := probe.apply(&host); err != nil {
		t.Fatal(err)
	}
	return host, probe
}

type stepFunc func(ctx context.Context, run hostRunner, notes checkNotes) checkStep

func workspaceStep(ctx context.Context, run hostRunner, notes checkNotes) checkStep {
	return checkWorkspace(ctx, run, fleet.Host{Name: "build1", Workspace: checkTestPath}, notes)
}

func TestWorkspaceCheckTimeoutIsNotAnAbsence(t *testing.T) {
	for _, tc := range timeoutLangs() {
		t.Run(tc.name, func(t *testing.T) {
			notes := stepNotes(t, workspaceStep, checkStallRunner{stalls: argvStarts("test")}, checkTestStall, tc.lang)
			assertStepTimedOut(t, notes, tc.want, renderedNote(t, tc.lang, clitext.HostCheckWorkspaceMissing, clitext.Params{clitext.ParamPath: checkTestPath}))
		})
	}
}

func TestWorkspaceCheckRefusalIsAnAbsence(t *testing.T) {
	for _, tc := range timeoutLangs() {
		t.Run(tc.name, func(t *testing.T) {
			notes := stepNotes(t, workspaceStep, checkStallRunner{refuses: argvStarts("test")}, checkTestRound, tc.lang)
			assertNotesAre(t, notes, renderedNote(t, tc.lang, clitext.HostCheckWorkspaceMissing, clitext.Params{clitext.ParamPath: checkTestPath}))
		})
	}
}

func TestGitCheckTimeoutIsNotAnAbsence(t *testing.T) {
	for _, tc := range timeoutLangs() {
		t.Run(tc.name, func(t *testing.T) {
			notes := stepNotes(t, checkGit, checkStallRunner{stalls: argvStarts("git")}, checkTestStall, tc.lang)
			assertStepTimedOut(t, notes, tc.want, renderedNote(t, tc.lang, clitext.HostCheckGitMissing, nil))
		})
	}
}

func TestGitCheckRefusalIsAnAbsence(t *testing.T) {
	for _, tc := range timeoutLangs() {
		t.Run(tc.name, func(t *testing.T) {
			notes := stepNotes(t, checkGit, checkStallRunner{refuses: argvStarts("git")}, checkTestRound, tc.lang)
			assertNotesAre(t, notes, renderedNote(t, tc.lang, clitext.HostCheckGitMissing, nil))
		})
	}
}

func stepNotes(t *testing.T, step stepFunc, run hostRunner, round time.Duration, lang i18n.Language) []string {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), round)
	defer cancel()
	return step(ctx, run, checkNotes{messages: clitext.NewMessages(), lang: lang}).notes
}

func renderedNote(t *testing.T, lang i18n.Language, key clitext.Key, params clitext.Params) string {
	t.Helper()
	text, err := clitext.NewMessages().Text(lang, key, params)
	if err != nil {
		t.Fatal(err)
	}
	return text
}

func renderedLine(t *testing.T, lang i18n.Language, key clitext.Key, value string) string {
	t.Helper()
	return renderedNote(t, lang, key, clitext.Params{clitext.ParamValue: value})
}

func assertSummaryLines(t *testing.T, text string, lang i18n.Language, herrscher, workspace, git clitext.Key) {
	t.Helper()
	lines := []string{
		renderedLine(t, lang, clitext.HostReportHerrscher, renderedNote(t, lang, herrscher, nil)),
		renderedLine(t, lang, clitext.HostReportWorkspace, renderedNote(t, lang, workspace, nil)),
		renderedLine(t, lang, clitext.HostReportGit, renderedNote(t, lang, git, nil)),
	}
	for _, line := range lines {
		if !strings.Contains(text, line) {
			t.Fatalf("report %q lacks the summary line %q", text, line)
		}
	}
}

func assertStepTimedOut(t *testing.T, notes []string, want, absence string) {
	t.Helper()
	text := strings.Join(notes, "\n")
	assertLocalizedTimeout(t, text, want)
	if strings.Contains(text, absence) {
		t.Fatalf("step at its deadline reports the absence %q", absence)
	}
}

func assertNotesAre(t *testing.T, notes []string, want string) {
	t.Helper()
	if len(notes) != 1 || notes[0] != want {
		t.Fatalf("notes %q, want the absence note %q", notes, want)
	}
}

func assertStoppedByRound(t *testing.T, out checkOutcome) {
	t.Helper()
	if out.err != nil {
		t.Fatalf("check against a stalled host answered %v, want a report", out.err)
	}
	if out.elapsed >= checkTestSafety {
		t.Fatalf("step ran %v, want it stopped by its round", out.elapsed)
	}
}

func assertLocalizedTimeout(t *testing.T, text, want string) {
	t.Helper()
	if !strings.Contains(text, want) {
		t.Fatalf("report %q does not carry the localized timeout %q", text, want)
	}
	for _, raw := range []string{"signal", "killed", "true on", "fake", "context deadline"} {
		if strings.Contains(text, raw) {
			t.Fatalf("report %q shows the raw step output %q", text, raw)
		}
	}
}

func assertNoReadingsRecorded(t *testing.T, host fleet.Host, wantReachable bool) {
	t.Helper()
	if host.Load != nil || host.Cores != 0 || host.MemoryBytes != 0 || host.KeyChanged != "" {
		t.Fatalf("host recorded readings at the deadline: load=%v cores=%d memory=%d key=%q", host.Load, host.Cores, host.MemoryBytes, host.KeyChanged)
	}
	if flagTrue(host.Reachable) != wantReachable {
		t.Fatalf("host recorded reachable=%v at the deadline, want %t", flagTrue(host.Reachable), wantReachable)
	}
}

func flagTrue(flag *bool) bool {
	return flag != nil && *flag
}
