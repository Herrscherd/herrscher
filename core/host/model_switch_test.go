package host

import (
	"path/filepath"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/plugin"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/testsupport/warntest"
	"github.com/Herrscherd/herrscher/core/internal/transcripts"
	"github.com/Herrscherd/herrscher/core/modelcatalog"
)

func switchingPlugins() []plugin.Plugin {
	return []plugin.Plugin{servingPlugin(
		"alpha",
		contracts.ModelSpec{ID: "big", Label: "big", Arg: "big", Route: contracts.RouteNative, Default: true},
		contracts.ModelSpec{ID: "small", Label: "small", Arg: "small", Route: contracts.RouteNative},
	)}
}

const switchingPrices = `{
	"big": {"input_cost_per_token": 0.000005, "output_cost_per_token": 0.000025, "max_input_tokens": 1050000},
	"small": {"input_cost_per_token": 0.000001, "output_cost_per_token": 0.000005, "max_input_tokens": 200000}
}`

func switchingModels(t *testing.T) *modelcatalog.Discovery {
	t.Helper()
	statePath := filepath.Join(t.TempDir(), "state.json")
	writePrices(t, statePath, switchingPrices)
	return listedModelsAt(t, statePath, switchingPlugins())
}

func TestSessionWithoutAModelTakesTheWindowOfTheDefaultOne(t *testing.T) {
	registerPlugins(t, switchingPlugins())
	terms := knownTermsOfSessions(switchingModels(t))
	if got := terms(state.Session{Vendor: "alpha"}).Window; got != 1_050_000 {
		t.Fatalf("window = %d, want the 1050000 of the default model", got)
	}
	if got := terms(state.Session{Vendor: "beta"}).Window; got != 0 {
		t.Fatalf("window of a backend with no known model = %d, want 0", got)
	}
}

func TestLiveTermsFollowAModelSwitch(t *testing.T) {
	registerPlugins(t, switchingPlugins())
	st, err := state.LoadState(filepath.Join(t.TempDir(), "state.json"))
	if err != nil {
		t.Fatalf("LoadState: %v", err)
	}
	if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "s1", ChannelID: "c1", Vendor: "alpha", ModelID: "big"}, nil); err != nil {
		t.Fatalf("AddSession: %v", err)
	}
	policy := compactPolicy(t, 50)
	var entries []transcripts.Entry
	agent := newStandInAgent()
	needs := driverNeeds{
		name:  "s1",
		link:  agent.link(),
		terms: liveModelTerms(st, switchingModels(t), "s1"),
		sink:  sessionSink{Transcript: func(e transcripts.Entry) error { entries = append(entries, e); return nil }},
	}
	d := testDriver(needs)
	contextLimit := func() int {
		now := needs.modelNow()
		return policy.LimitFor(now.Vendor, now.Window)
	}

	if got := contextLimit(); got != 1_050_000 {
		t.Fatalf("contextLimit on big = %d, want 1050000", got)
	}
	if got := needs.modelNow().Rates.Input; got != 5 {
		t.Fatalf("input price on big = %v, want 5", got)
	}

	if _, err := st.SetBackendTarget("s1", "alpha", "", "small"); err != nil {
		t.Fatalf("SetBackendTarget: %v", err)
	}
	if got := contextLimit(); got != 200_000 {
		t.Fatalf("contextLimit after switch to small = %d, want 200000: compaction would fire at the old window", got)
	}
	if got := needs.modelNow().Rates.Input; got != 1 {
		t.Fatalf("input price after switch to small = %v, want 1", got)
	}

	agent.answers(t, d, inputFrame("question"), contracts.Event{Body: contracts.ReplyEvent{Text: "hi", Spend: contracts.Spend{TokensIn: 1000}}})
	want := 1000 * 1.0 / 1_000_000
	if len(entries) != 2 || entries[1].Cost != want {
		t.Fatalf("estimate after switch = %+v, want a reply costing %v at the small model's price", entries, want)
	}
}

func TestUnofferedModelWarnsOnceForTheSession(t *testing.T) {
	registerPlugins(t, switchingPlugins())
	logs := warntest.CaptureDefaultLog(t)
	st, err := state.LoadState(filepath.Join(t.TempDir(), "state.json"))
	if err != nil {
		t.Fatalf("LoadState: %v", err)
	}
	if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "s1", ChannelID: "c1", Vendor: "alpha", ModelID: "big"}, nil); err != nil {
		t.Fatalf("AddSession: %v", err)
	}
	if _, err := st.SetBackendTarget("s1", "alpha", "", "gone"); err != nil {
		t.Fatalf("SetBackendTarget: %v", err)
	}
	needs := driverNeeds{name: "s1", terms: liveModelTerms(st, switchingModels(t), "s1")}
	for range 10 {
		needs.modelNow()
	}
	if got := strings.Count(logs.String(), "no longer resolves"); got != 1 {
		t.Fatalf("warnings for an unoffered model = %d over 10 uses, want exactly 1: %s", got, logs.String())
	}
	for _, want := range []string{"session=s1", "model=gone", "err="} {
		if !strings.Contains(logs.String(), want) {
			t.Fatalf("warning lacks %q: %s", want, logs.String())
		}
	}
	if got := needs.modelNow().Vendor; got != "alpha" {
		t.Fatalf("vendor after the unoffered model = %q, want the session vendor alpha", got)
	}
}
