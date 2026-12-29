package compaction

import (
	"errors"
	"fmt"
	"slices"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/backend"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher-contracts/plugin"
	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/compactwire"
	"github.com/Herrscherd/herrscher/core/historywire"
	"github.com/Herrscherd/herrscher/core/internal/testsupport/eventview"
)

func TestTheStagesRunInOrderWithTheRequestOfTheSession(t *testing.T) {
	var order []string
	stage := leaving(120_000)
	stage.takes = func() { order = append(order, "oak") }
	bridge := &fakeBridge{during: func() { order = append(order, "backend") }}
	fixture := newRunnerFixture(t, settingsOf(80, oakPlugin(stage)), bridge)
	fixture.Measured(150_000)
	if _, err := fixture.Request("keep the plan", func() bool { return true }); err != nil {
		t.Fatal(err)
	}
	fixture.Manual(t.Context())
	if !slices.Equal(order, []string{"oak", "backend"}) {
		t.Fatalf("stages ran as %v, want oak then the backend", order)
	}
	want := backend.CompactRequest{
		Session: contracts.SessionInfo{
			Name: sessionName, Incarnation: "inc-1", Backend: backendfixture.Kind,
			AutoCompactPercent: 80, ContextWindow: windowTokens, Language: i18n.French,
		},
		Trigger: contracts.TriggerManual, UsageMeasured: true, TokensUsed: 120_000, TokenLimit: windowTokens, Instruction: "keep the plan",
	}
	got := bridge.requests[0]
	if got.Session.Name != want.Session.Name || got.Session.Incarnation != want.Session.Incarnation || got.Session.Backend != want.Session.Backend ||
		got.Session.AutoCompactPercent != want.Session.AutoCompactPercent || got.Session.ContextWindow != want.Session.ContextWindow || got.Session.Language != want.Session.Language {
		t.Fatalf("session of the request = %+v, want %+v", got.Session, want.Session)
	}
	if got.Trigger != want.Trigger || got.UsageMeasured != want.UsageMeasured || got.TokensUsed != want.TokensUsed || got.TokenLimit != want.TokenLimit || got.Instruction != want.Instruction {
		t.Fatalf("request = %+v, want %+v", got, want)
	}
	fixture.Manual(t.Context())
	if again := bridge.requests[1].Instruction; again != "" {
		t.Fatalf("instruction of the next compaction = %q, want none", again)
	}
}

func TestACompactionIsRunningOnlyWhileItsStagesRun(t *testing.T) {
	bridge := &fakeBridge{}
	fixture := newRunnerFixture(t, settingsOf(80), bridge)
	var during bool
	bridge.during = func() { during = fixture.Running() }
	if fixture.Running() {
		t.Fatal("Running() = true before any compaction")
	}
	fixture.Manual(t.Context())
	if !during || fixture.Running() {
		t.Fatalf("Running() = %t during and %t after, want true then false", during, fixture.Running())
	}
}

func TestTheEventsCarryTheTokensOnlyWhenTheyAreMeasured(t *testing.T) {
	tests := []struct {
		name   string
		result backend.CompactResult
		want   int
	}{
		{name: "measured", result: measured(20_000), want: 20_000},
		{name: "not measured", result: unmeasured()},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			fixture := newRunnerFixture(t, settingsOf(50), answering(tc.result))
			fixture.turnEndsAt(t, 150_000)
			started := fixture.voice.of(contracts.EventCompactionStarted)
			begun := eventview.BodyAs[contracts.CompactionStartedEvent](started[0].Body)
			if len(started) != 1 || begun.Tokens != 150_000 || begun.Trigger != contracts.TriggerAutomatic {
				t.Fatalf("started events = %+v, want the reading of an automatic compaction", started)
			}
			done := fixture.onlyDone(t)
			payload := eventview.BodyAs[contracts.CompactionDoneEvent](done.Body)
			if payload.TokensAfter != tc.want || payload.Trigger != contracts.TriggerAutomatic {
				t.Fatalf("done event = %+v with %+v, want %d tokens of an automatic compaction", done, payload, tc.want)
			}
		})
	}
}

func TestABackendWithoutCompactorIsRefusedBeforeItIsAsked(t *testing.T) {
	stage := leaving(0)
	fixture := newRunnerFixture(t, settingsOf(80, oakPlugin(stage)), &fakeBridge{})
	fixture.vendor = "otherkind"
	if err := fixture.Supported(); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("Supported() = %v, want ErrUnsupported", err)
	}
	fixture.Manual(t.Context())
	if len(stage.requests) != 0 || len(fixture.bridge.requests) != 0 || len(fixture.voice.of(contracts.EventCompactionStarted)) != 0 {
		t.Fatal("a stage ran for a backend that cannot compact")
	}
	failure, payload := fixture.onlyFailure(t)
	if failure.Notice == nil || failure.Notice.Code != contracts.CodeCompactUnavailable {
		t.Fatalf("notice = %+v, want compact.unavailable", failure.Notice)
	}
	if payload.Notice == nil || payload.Notice.Code != contracts.CodeCompactUnavailable || payload.Trigger != contracts.TriggerManual {
		t.Fatalf("payload = %+v, want the notice of a manual compaction", payload)
	}
}

func TestTheSupportOfABackendIsReadFromItsManifest(t *testing.T) {
	settings := settingsOf(80)
	settings.Backends = []plugin.Plugin{
		backendPlugin("cedar", contracts.Capabilities{Compactor: true}),
		backendPlugin(backendfixture.Kind, contracts.Capabilities{}),
	}
	fixture := newRunnerFixture(t, settings, &fakeBridge{})
	if err := fixture.Supported(); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("Supported() = %v for a manifest without compactor, want ErrUnsupported", err)
	}
	fixture.vendor = "cedar"
	if err := fixture.Supported(); err != nil {
		t.Fatalf("Supported() = %v for a manifest with a compactor", err)
	}
}

func TestABackendThatDeclaresAPortItLacksIsReportedOnce(t *testing.T) {
	fixture := newRunnerFixture(t, settingsOf(80), failing(fmt.Errorf("answer: %w", compactwire.ErrNoCompactor)))
	fixture.Manual(t.Context())
	fixture.Manual(t.Context())
	got := fixture.warnings.of(clitext.WarnCompactorPortMissing)
	if len(got) != 1 || got[0].params[clitext.ParamName] != backendfixture.Kind {
		t.Fatalf("warnings = %+v, want one that names the backend", got)
	}
	if len(fixture.voice.failures) != 2 {
		t.Fatalf("failures = %d, want one for each compaction", len(fixture.voice.failures))
	}
}

func TestAMalformedNoticeIsReportedAndKeepsTheResult(t *testing.T) {
	result := measured(3)
	result.Note = "shorter"
	bridge := &fakeBridge{answers: []compactAnswer{{result: result, err: fmt.Errorf("frame: %w", compactwire.ErrNoticeMalformed)}}}
	fixture := newRunnerFixture(t, settingsOf(80), bridge)
	fixture.Manual(t.Context())
	if done := eventview.BodyAs[contracts.CompactionDoneEvent](fixture.onlyDone(t).Body); done.TokensAfter != 3 {
		t.Fatalf("done event = %+v, want the figures", done)
	}
	if published := fixture.voice.published; len(published) != 1 || eventview.BodyAs[contracts.StatusTextEvent](published[0].Body).Text != "shorter" {
		t.Fatalf("published = %+v, want the note on its own", published)
	}
	got := fixture.warnings.of(clitext.WarnSessionCompactionNotice)
	if len(got) != 1 || !errors.Is(got[0].cause, compactwire.ErrNoticeMalformed) || got[0].params[clitext.ParamName] != sessionName {
		t.Fatalf("warnings = %+v, want one that names the session and its cause", got)
	}
}

func TestAStageReadsAndPrunesTheHistoryOfTheSession(t *testing.T) {
	bridge := &fakeBridge{history: contracts.History{Messages: []contracts.HistoryMessage{{}}}}
	stage := leaving(0)
	fixture := newRunnerFixture(t, settingsOf(80, oakPlugin(stage)), bridge)
	fixture.Manual(t.Context())
	editor := stage.requests[0].History
	if editor == nil {
		t.Fatal("the stage received no history editor")
	}
	history, err := editor.ReadHistory(t.Context())
	if err != nil || len(history.Messages) != 1 {
		t.Fatalf("ReadHistory = %+v, %v, want the history of the session", history, err)
	}
	edits := []contracts.HistoryEdit{{CallID: "c1"}}
	outcome, err := editor.PruneHistory(t.Context(), edits)
	if err != nil || outcome.Edited != 1 || len(bridge.edits) != 1 || bridge.edits[0].CallID != "c1" {
		t.Fatalf("PruneHistory = %+v, %v after %+v, want the edits of the stage", outcome, err, bridge.edits)
	}
}

func TestAStageGetsNoEditorWhenTheBackendDeclaresNone(t *testing.T) {
	stage := leaving(0)
	settings := settingsOf(80, oakPlugin(stage))
	settings.Backends = []plugin.Plugin{backendPlugin(backendfixture.Kind, contracts.Capabilities{Compactor: true})}
	fixture := newRunnerFixture(t, settings, &fakeBridge{})
	fixture.Manual(t.Context())
	if editor := stage.requests[0].History; editor != nil {
		t.Fatalf("history editor = %+v, want none", editor)
	}
}

func TestABackendWithoutTheHistoryPortItDeclaresIsReportedOnce(t *testing.T) {
	stage := leaving(0)
	fixture := newRunnerFixture(t, settingsOf(80, oakPlugin(stage)), &fakeBridge{historyErr: historywire.ErrNoHistoryEditor})
	fixture.Manual(t.Context())
	editor := stage.requests[0].History
	if _, err := editor.ReadHistory(t.Context()); !errors.Is(err, historywire.ErrNoHistoryEditor) {
		t.Fatalf("ReadHistory = %v, want ErrNoHistoryEditor", err)
	}
	if _, err := editor.PruneHistory(t.Context(), nil); !errors.Is(err, historywire.ErrNoHistoryEditor) {
		t.Fatalf("PruneHistory = %v, want ErrNoHistoryEditor", err)
	}
	got := fixture.warnings.of(clitext.WarnHistoryPortMissing)
	if len(got) != 1 || got[0].params[clitext.ParamName] != backendfixture.Kind {
		t.Fatalf("warnings = %+v, want one that names the backend", got)
	}
}
