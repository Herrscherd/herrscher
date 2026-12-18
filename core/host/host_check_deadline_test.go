package host

import (
	"context"
	"io"
	"os/exec"
	"strings"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const (
	checkTestStall    = 50 * time.Millisecond
	checkTestKeyRound = 500 * time.Millisecond
	checkTestRound    = 2 * time.Second
	checkTestSafety   = 3 * time.Second
	checkStallFor     = "5"
	checkTestPath     = "/srv/herrscher"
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

type checkOutcome struct {
	text    string
	elapsed time.Duration
	host    state.Host
	err     error
}

func runCheckWithStalls(t *testing.T, stalls func(argv []string) bool, rounds checkRounds, lang i18n.Language) checkOutcome {
	t.Helper()
	const name = "build1"
	st := state.NewState(t.TempDir() + "/s.json")
	if err := st.AddHost(state.Host{Name: name}); err != nil {
		t.Fatal(err)
	}
	open := func(*hostMessages, languageSource, io.Writer, RuntimeLayout, state.Host) (hostRunner, error) {
		return checkStallRunner{stalls: stalls}, nil
	}
	plan := checkPlan{open: open, rounds: rounds}
	ctx, cancel := context.WithTimeout(t.Context(), checkTestSafety)
	defer cancel()

	started := time.Now()
	text, err := checkRegisteredHost(ctx, plan, newHostMessages(), clitext.NewMessages(), fixedLanguageSource(lang), io.Discard, RuntimeLayout{}, st, contracts.Input{Args: map[string]string{paramName: name}})
	elapsed := time.Since(started)
	host, _ := st.FindHost(name)
	return checkOutcome{text: text, elapsed: elapsed, host: host, err: err}
}

func TestHostCheckReachStepStopsAtItsRound(t *testing.T) {
	for _, tc := range []struct {
		name string
		lang i18n.Language
		want string
	}{
		{name: "fr", lang: i18n.French, want: "délai dépassé"},
		{name: "en", lang: i18n.English, want: "timed out"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rounds := checkRounds{version: checkTestRound, reach: checkTestStall, probe: checkTestRound}
			out := runCheckWithStalls(t, argvStarts(valueTrue), rounds, tc.lang)
			assertStoppedByRound(t, out)
			assertLocalizedTimeout(t, out.text, tc.want)
			assertNoReadingsRecorded(t, out.host)
		})
	}
}

func TestHostCheckProbeStepStopsAtItsRound(t *testing.T) {
	rounds := checkRounds{version: checkTestRound, reach: checkTestRound, probe: checkTestStall}
	out := runCheckWithStalls(t, argvStarts("sh"), rounds, i18n.English)
	if out.err != nil {
		t.Fatalf("check with a stalled probe answered %v, want a report", out.err)
	}
	if out.elapsed >= checkTestSafety {
		t.Fatalf("probe step ran %v, want it stopped by its round", out.elapsed)
	}
	if out.host.Reachable == nil || !*out.host.Reachable {
		t.Fatal("the reach step succeeded, the host must be recorded reachable")
	}
	if out.host.Load != nil || out.host.Cores != 0 || out.host.MemoryBytes != 0 {
		t.Fatalf("probe recorded readings at the deadline: load=%v cores=%d memory=%d", out.host.Load, out.host.Cores, out.host.MemoryBytes)
	}
}

func TestHostKeyScanStopsAtItsRoundLocalized(t *testing.T) {
	for _, tc := range []struct {
		name string
		lang i18n.Language
		want string
	}{
		{name: "fr", lang: i18n.French, want: "délai dépassé"},
		{name: "en", lang: i18n.English, want: "timed out"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			host, probe := runKeyScanUnderRound(t, tc.lang)
			assertLocalizedTimeout(t, strings.Join(probe.notes, "\n"), tc.want)
			if host.HostKey != checkTestPinned || host.KeyChanged != "" || probe.scanned != "" {
				t.Fatalf("key scan at the deadline changed the pin: pinned=%q changed=%q scanned=%q", host.HostKey, host.KeyChanged, probe.scanned)
			}
		})
	}
}

func runKeyScanUnderRound(t *testing.T, lang i18n.Language) (state.Host, hostProbe) {
	t.Helper()
	fakeSSH(t, "exec sleep "+checkStallFor)
	host := state.Host{Name: "build1", SSH: checkTestSSH, HostKey: checkTestPinned}
	ctx, cancel := context.WithTimeout(t.Context(), checkTestKeyRound)
	defer cancel()
	probe := probeHost(ctx, newHostMessages(), clitext.NewMessages(), lang, host, nil, true, 0)
	if err := probe.apply(&host); err != nil {
		t.Fatal(err)
	}
	return host, probe
}

type stepFunc func(ctx context.Context, run hostRunner, notes checkNotes) checkStep

func workspaceStep(ctx context.Context, run hostRunner, notes checkNotes) checkStep {
	return checkWorkspace(ctx, run, state.Host{Name: "build1", Workspace: checkTestPath}, notes)
}

func TestWorkspaceCheckTimeoutIsNotAnAbsence(t *testing.T) {
	for _, tc := range []struct {
		name string
		lang i18n.Language
		want string
	}{
		{name: "fr", lang: i18n.French, want: "délai dépassé"},
		{name: "en", lang: i18n.English, want: "timed out"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			notes := stepNotes(t, workspaceStep, checkStallRunner{stalls: argvStarts("test")}, checkTestStall, tc.lang)
			assertStepTimedOut(t, notes, tc.want, renderedNote(t, tc.lang, clitext.HostCheckWorkspaceMissing, clitext.Params{clitext.ParamPath: checkTestPath}))
		})
	}
}

func TestWorkspaceCheckRefusalIsAnAbsence(t *testing.T) {
	for _, tc := range []struct {
		name string
		lang i18n.Language
	}{
		{name: "fr", lang: i18n.French},
		{name: "en", lang: i18n.English},
	} {
		t.Run(tc.name, func(t *testing.T) {
			notes := stepNotes(t, workspaceStep, checkStallRunner{refuses: argvStarts("test")}, checkTestRound, tc.lang)
			assertNotesAre(t, notes, renderedNote(t, tc.lang, clitext.HostCheckWorkspaceMissing, clitext.Params{clitext.ParamPath: checkTestPath}))
		})
	}
}

func TestGitCheckTimeoutIsNotAnAbsence(t *testing.T) {
	for _, tc := range []struct {
		name string
		lang i18n.Language
		want string
	}{
		{name: "fr", lang: i18n.French, want: "délai dépassé"},
		{name: "en", lang: i18n.English, want: "timed out"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			notes := stepNotes(t, checkGit, checkStallRunner{stalls: argvStarts("git")}, checkTestStall, tc.lang)
			assertStepTimedOut(t, notes, tc.want, renderedNote(t, tc.lang, clitext.HostCheckGitMissing, nil))
		})
	}
}

func TestGitCheckRefusalIsAnAbsence(t *testing.T) {
	for _, tc := range []struct {
		name string
		lang i18n.Language
	}{
		{name: "fr", lang: i18n.French},
		{name: "en", lang: i18n.English},
	} {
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

func assertNoReadingsRecorded(t *testing.T, host state.Host) {
	t.Helper()
	if host.Load != nil || host.Cores != 0 || host.MemoryBytes != 0 || host.KeyChanged != "" {
		t.Fatalf("host recorded readings at the deadline: load=%v cores=%d memory=%d key=%q", host.Load, host.Cores, host.MemoryBytes, host.KeyChanged)
	}
}
