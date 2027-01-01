package compaction

import (
	"cmp"
	"context"
	"log/slog"
	"sync"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/backend"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher-contracts/plugin"
	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/testsupport/eventview"
)

const (
	windowTokens = 200_000
	sessionName  = "s1"
)

type compactAnswer struct {
	result backend.CompactResult
	err    error
}

type fakeBridge struct {
	answers    []compactAnswer
	requests   []backend.CompactRequest
	history    contracts.History
	historyErr error
	edits      []contracts.HistoryEdit
	during     func()
}

func (b *fakeBridge) Compact(_ context.Context, req backend.CompactRequest, _ func(backend.Event)) (backend.CompactResult, error) {
	b.requests = append(b.requests, req)
	if b.during != nil {
		b.during()
	}
	if len(b.answers) == 0 {
		return measured(windowTokens / 10), nil
	}
	answer := b.answers[0]
	if len(b.answers) > 1 {
		b.answers = b.answers[1:]
	}
	return answer.result, answer.err
}

func (b *fakeBridge) ReadHistory(context.Context) (contracts.History, error) {
	return b.history, b.historyErr
}

func (b *fakeBridge) PruneHistory(_ context.Context, edits []contracts.HistoryEdit) (contracts.PruneOutcome, error) {
	b.edits = edits
	return contracts.PruneOutcome{Edited: len(edits)}, b.historyErr
}

func measured(after int) backend.CompactResult {
	return backend.CompactResult{TokensAfter: after, TokensMeasured: true, Done: true}
}

func unmeasured() backend.CompactResult {
	return backend.CompactResult{TokensAfter: 1, Done: true}
}

func answering(results ...backend.CompactResult) *fakeBridge {
	bridge := &fakeBridge{}
	for index := range results {
		bridge.answers = append(bridge.answers, compactAnswer{result: results[index]})
	}
	return bridge
}

func failing(err error) *fakeBridge {
	return &fakeBridge{answers: []compactAnswer{{err: err}}}
}

type fakeVoice struct {
	events    []contracts.Event
	published []contracts.Event
	notices   []contracts.Notice
	fallbacks []contracts.Event
	failures  []Failure
}

func (v *fakeVoice) Show(_ context.Context, event contracts.Event) {
	v.events = append(v.events, event)
}

func (v *fakeVoice) Say(_ context.Context, event contracts.Event) {
	v.events = append(v.events, event)
}

func (v *fakeVoice) Publish(event contracts.Event) {
	v.published = append(v.published, event)
}

func (v *fakeVoice) Notify(_ context.Context, notice contracts.Notice, fallback func() contracts.Event) {
	v.notices = append(v.notices, notice)
	v.fallbacks = append(v.fallbacks, fallback())
}

func (v *fakeVoice) Fail(_ context.Context, failure Failure) {
	v.failures = append(v.failures, failure)
}

func (v *fakeVoice) of(kind contracts.EventType) []contracts.Event {
	var found []contracts.Event
	for index := range v.events {
		if eventview.Of(v.events[index]).Type == kind {
			found = append(found, v.events[index])
		}
	}
	return found
}

type warning struct {
	cause  error
	key    clitext.Key
	params map[string]any
}

type warnings struct {
	mu   sync.Mutex
	seen []warning
}

func (w *warnings) add(cause error, key clitext.Key, params map[string]any) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.seen = append(w.seen, warning{cause: cause, key: key, params: params})
}

func (w *warnings) of(key clitext.Key) []warning {
	w.mu.Lock()
	defer w.mu.Unlock()
	var found []warning
	for _, entry := range w.seen {
		if entry.key == key {
			found = append(found, entry)
		}
	}
	return found
}

func backendPlugin(kind string, capabilities contracts.Capabilities) plugin.Plugin {
	return plugin.Plugin{Manifest: contracts.Manifest{Kind: kind, Category: contracts.CategoryBackend, Capabilities: capabilities}}
}

func oakPlugin(compactor backend.Compactor) plugin.Plugin {
	return plugin.Plugin{
		Manifest:  contracts.Manifest{Kind: "oak", Category: contracts.CategoryCompactor},
		Compactor: func(context.Context, contracts.PluginConfig) (backend.Compactor, error) { return compactor, nil },
	}
}

func noEnv(string) string {
	return ""
}

func settingsOf(percent int, plugins ...plugin.Plugin) Settings {
	stack := make([]string, 0, len(plugins)+1)
	for index := range plugins {
		stack = append(stack, plugins[index].Manifest.Kind)
	}
	return Settings{
		Messages:   clitext.NewMessages(),
		Percent:    &percent,
		Stack:      append(stack, backend.CompactStageBackend),
		Backends:   []plugin.Plugin{backendPlugin(backendfixture.Kind, contracts.Capabilities{Compactor: true, HistoryEditor: true})},
		Compactors: plugins,
		Getenv:     noEnv,
		Warn:       (&warnings{}).add,
	}
}

func policyOf(t *testing.T, settings Settings) *Policy {
	t.Helper()
	policy, err := NewPolicy(t.Context(), settings)
	if err != nil {
		t.Fatal(err)
	}
	return policy
}

type runnerFixture struct {
	*Runner

	bridge   *fakeBridge
	voice    *fakeVoice
	warnings *warnings
	runs     []StageRun
	percent  int
	vendor   string
	now      time.Time
}

func newRunnerFixture(t *testing.T, settings Settings, bridge *fakeBridge) *runnerFixture {
	t.Helper()
	fixture := &runnerFixture{bridge: bridge, voice: &fakeVoice{}, warnings: &warnings{}, vendor: backendfixture.Kind, now: time.Unix(1_700_000_000, 0)}
	settings.Warn = fixture.warnings.add
	policy := policyOf(t, settings)
	fixture.percent = policy.PercentFor(nil)
	texts := settings.Messages.For(i18n.English)
	fixture.Runner = NewRunner(Needs{
		Session:     sessionName,
		Incarnation: "inc-1",
		Policy:      policy,
		Percent:     func() int { return fixture.percent },
		Model:       func() Model { return Model{Vendor: fixture.vendor, Window: windowTokens} },
		Language:    func() i18n.Language { return i18n.French },
		Bridge:      bridge,
		Voice:       fixture.voice,
		Text:        func(key clitext.Key, params map[string]any) string { return texts.Text(key, params) },
		Record:      func(_ context.Context, runs []StageRun) { fixture.runs = append(fixture.runs, runs...) },
		Warn:        fixture.warnings.add,
		Now:         func() time.Time { return fixture.now },
		Log:         slog.New(slog.DiscardHandler),
	})
	return fixture
}

func (f *runnerFixture) turnEndsAt(t *testing.T, tokens int) {
	t.Helper()
	f.Measured(tokens)
	f.Automatic(t.Context())
}

func (f *runnerFixture) onlyDone(t *testing.T) contracts.Event {
	t.Helper()
	done := f.voice.of(contracts.EventCompactionDone)
	if len(done) != 1 {
		t.Fatalf("done events = %+v, want one", done)
	}
	return done[0]
}

func (f *runnerFixture) notesSaid() []string {
	var texts []string
	for _, event := range f.voice.of(contracts.EventStatus) {
		texts = append(texts, eventview.Of(event).Text)
	}
	return texts
}

func (f *runnerFixture) onlyFailure(t *testing.T) (Failure, contracts.CompactionFailedEvent) {
	t.Helper()
	if len(f.voice.failures) != 1 {
		t.Fatalf("failures = %+v, want one", f.voice.failures)
	}
	payload, ok := f.voice.failures[0].Event.Body.(contracts.CompactionFailedEvent)
	if !ok {
		t.Fatalf("failure = %+v, want a compaction failure", f.voice.failures[0].Event)
	}
	return f.voice.failures[0], payload
}

type fakeStage struct {
	result   backend.CompactResult
	err      error
	takes    func()
	requests []backend.CompactRequest
}

func (s *fakeStage) Compact(_ context.Context, req backend.CompactRequest, _ func(backend.Event)) (backend.CompactResult, error) {
	s.requests = append(s.requests, req)
	if s.takes != nil {
		s.takes()
	}
	return s.result, s.err
}

type triggeredStage struct {
	*fakeStage

	percent int
}

func (s triggeredStage) TriggerPercent() int {
	return s.percent
}

func statsOf(stage string, outcome contracts.CompactOutcome) *contracts.CompactStats {
	return &contracts.CompactStats{Stage: stage, Outcome: cmp.Or(outcome, contracts.CompactDone)}
}
