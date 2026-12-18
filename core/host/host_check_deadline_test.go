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
	checkTestRound  = 50 * time.Millisecond
	checkTestSafety = 3 * time.Second
	checkStallFor   = "1000"
)

type checkStallRunner struct {
	stalls func(argv []string) bool
}

func (r checkStallRunner) Command(ctx context.Context, _ string, argv ...string) *exec.Cmd {
	if r.stalls(argv) {
		return exec.CommandContext(ctx, "sleep", checkStallFor)
	}
	return exec.CommandContext(ctx, valueTrue)
}

func (r checkStallRunner) Copy(ctx context.Context, _, _ string) *exec.Cmd {
	return exec.CommandContext(ctx, valueTrue)
}

func (checkStallRunner) Describe() string { return "fake" }

func stallsOn(first string) func(argv []string) bool {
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

func runCheckWithStalls(t *testing.T, stalls func(argv []string) bool, lang i18n.Language) checkOutcome {
	t.Helper()
	const name = "build1"
	st := state.NewState(t.TempDir() + "/s.json")
	if err := st.AddHost(state.Host{Name: name}); err != nil {
		t.Fatal(err)
	}
	open := func(*hostMessages, languageSource, io.Writer, RuntimeLayout, state.Host) (hostRunner, error) {
		return checkStallRunner{stalls: stalls}, nil
	}
	plan := checkPlan{open: open, rounds: checkRounds{version: checkTestRound, reach: checkTestRound, probe: checkTestRound}}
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
			out := runCheckWithStalls(t, stallsOn(valueTrue), tc.lang)
			assertStoppedByRound(t, out)
			assertLocalizedTimeout(t, out.text, tc.want)
			assertNoReadingsRecorded(t, out.host)
		})
	}
}

func TestHostCheckProbeStepStopsAtItsRound(t *testing.T) {
	out := runCheckWithStalls(t, stallsOn("sh"), i18n.English)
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
	for _, raw := range []string{"signal", "killed", "true on", "fake"} {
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
