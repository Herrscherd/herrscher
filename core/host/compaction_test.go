package host

import (
	"context"
	"fmt"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/backend"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher-contracts/plugin"
	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/compactwire"
	"github.com/Herrscherd/herrscher/core/contextwindow"
	"github.com/Herrscherd/herrscher/core/internal/session/backlog"
	"github.com/Herrscherd/herrscher/core/internal/session/bridgelink"
	"github.com/Herrscherd/herrscher/core/internal/session/compaction"
	"github.com/Herrscherd/herrscher/core/internal/session/live"
	"github.com/Herrscherd/herrscher/core/internal/testsupport/eventview"
	"github.com/Herrscherd/herrscher/core/modelcatalog"
)

const quietWindow = 150 * time.Millisecond

type compactFixture struct {
	driver            *live.Session
	link              *bridgelink.Link
	toBridge          chan contracts.Event
	from              chan contracts.Event
	mu                sync.Mutex
	emitted           []contracts.Event
	seen              chan struct{}
	callID            string
	endedWhileRunning bool
	percent           atomic.Int32
}

func (f *compactFixture) relayRequests(ctx context.Context, raw <-chan contracts.Event) {
	for {
		select {
		case <-ctx.Done():
			return
		case event := <-raw:
			if request, isRequest := event.Body.(contracts.CompactEvent); isRequest {
				f.mu.Lock()
				f.callID = request.CallID
				f.mu.Unlock()
			}
			select {
			case f.toBridge <- event:
			case <-ctx.Done():
				return
			}
		}
	}
}

func (f *compactFixture) relayAnswers(ctx context.Context, bridge chan<- contracts.Event) {
	for {
		select {
		case <-ctx.Done():
			return
		case event := <-f.from:
			f.mu.Lock()
			event = withCallID(event, f.callID)
			f.mu.Unlock()
			select {
			case bridge <- event:
			case <-ctx.Done():
				return
			}
		}
	}
}

func (f *compactFixture) tap(event contracts.Event) {
	f.mu.Lock()
	f.emitted = append(f.emitted, event)
	if event.Body.Type() == contracts.EventCompactionDone {
		f.endedWhileRunning = f.driver.Compaction.Running()
	}
	f.mu.Unlock()
	select {
	case f.seen <- struct{}{}:
	default:
	}
}

func (f *compactFixture) compactionRunningAtEnd() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.endedWhileRunning
}

func withCallID(event contracts.Event, callID string) contracts.Event {
	switch body := event.Body.(type) {
	case contracts.CompactProgressEvent:
		body.CallID = callID
		event.Body = body
	case contracts.CompactResultEvent:
		body.CallID = callID
		event.Body = body
	case contracts.CompactErrorEvent:
		body.CallID = callID
		event.Body = body
	}
	return event
}

func (f *compactFixture) emittedOf(kind contracts.EventType) []contracts.Event {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []contracts.Event
	for index := range f.emitted {
		if f.emitted[index].Body.Type() == kind {
			out = append(out, f.emitted[index])
		}
	}
	return out
}

func newCompactFixture(t *testing.T, policy *compaction.Policy) *compactFixture {
	t.Helper()
	return newConfiguredCompactFixture(t, backendfixture.Kind, policy, func(*driverNeeds) {})
}

func newConfiguredCompactFixture(t *testing.T, vendor string, policy *compaction.Policy, configure func(*driverNeeds)) *compactFixture {
	t.Helper()
	t.Setenv(contextwindow.EnvVar(), "")
	f := &compactFixture{toBridge: make(chan contracts.Event, 16), from: make(chan contracts.Event, 16), seen: make(chan struct{}, 64)}
	raw := make(chan contracts.Event, 16)
	bridgeIn := make(chan contracts.Event, 16)
	f.percent.Store(int32(policy.PercentFor(nil)))
	needs := driverNeeds{
		name:    "s1",
		link:    bridgelink.New(raw, bridgeIn),
		publish: f.tap,
		terms:   func() modelcatalog.Terms { return modelcatalog.Terms{Vendor: vendor} },
		policy:  policy,
		percent: func() int { return int(f.percent.Load()) },
	}
	configure(&needs)
	f.link = needs.link
	f.driver = testDriver(needs)
	ctx, cancel := context.WithCancel(context.Background())
	stopped := make(chan struct{})
	t.Cleanup(func() {
		cancel()
		<-stopped
	})
	go f.relayRequests(ctx, raw)
	go f.relayAnswers(ctx, bridgeIn)
	go func() {
		defer close(stopped)
		f.driver.Run(ctx)
	}()
	return f
}

func compactSettings(percent int, names ...string) compaction.Settings {
	return compaction.Settings{
		Messages: clitext.NewMessages(),
		Percent:  new(percent),
		Stack:    names,
		Backends: []plugin.Plugin{{Manifest: contracts.Manifest{
			Kind:         backendfixture.Kind,
			Category:     contracts.CategoryBackend,
			Capabilities: contracts.Capabilities{Compactor: true, HistoryEditor: true},
		}}},
		Getenv: func(string) string { return "" },
		Warn:   func(error, clitext.Key, map[string]any) {},
	}
}

func withStage(settings compaction.Settings, name string, stage backend.Compactor) compaction.Settings {
	settings.Compactors = append(settings.Compactors, plugin.Plugin{
		Manifest:  contracts.Manifest{Kind: name, Category: contracts.CategoryCompactor},
		Compactor: func(context.Context, contracts.PluginConfig) (backend.Compactor, error) { return stage, nil },
	})
	return settings
}

func policyOf(t *testing.T, settings compaction.Settings) *compaction.Policy {
	t.Helper()
	policy, err := compaction.NewPolicy(t.Context(), settings)
	if err != nil {
		t.Fatalf("NewPolicy: %v", err)
	}
	return policy
}

func compactPolicy(t *testing.T, percent int) *compaction.Policy {
	t.Helper()
	return policyOf(t, compactSettings(percent))
}

func askCompaction(t *testing.T, d *live.Session) {
	t.Helper()
	joined, err := d.Compaction.Request("", func() bool {
		return d.Backlog.Send(backlog.Item{Event: contracts.Event{Body: contracts.CompactNowEvent{}}}) == nil
	})
	if err != nil || joined {
		t.Fatalf("compaction request = joined %t, %v, want it queued", joined, err)
	}
}

func compactionDoneEvent(tokens int) contracts.Event {
	return contracts.Event{Body: contracts.CompactionDoneEvent{Trigger: contracts.TriggerManual, TokensAfter: tokens}}
}

func nextFrame(t *testing.T, f *compactFixture) contracts.Event {
	t.Helper()
	select {
	case event := <-f.toBridge:
		return event
	case <-time.After(2 * time.Second):
		t.Fatal("no frame reached the bridge")
	}
	return contracts.Event{}
}

func expectNoFrame(t *testing.T, f *compactFixture) {
	t.Helper()
	select {
	case event := <-f.toBridge:
		t.Fatalf("frame %+v reached the bridge, want none", event)
	case <-time.After(quietWindow):
	}
}

func openTurn(t *testing.T, f *compactFixture, tokensIn int) {
	t.Helper()
	mustPush(t, f.driver.Backlog, backlog.Item{Event: contracts.Event{Body: contracts.InputEvent{Text: "vas-y"}}})
	if in := nextFrame(t, f); in.Body.Type() != contracts.EventInput {
		t.Fatalf("frame = %+v, want the input turn", in)
	}
	f.from <- contracts.Event{Body: contracts.ReplyEvent{Text: "fini", Spend: contracts.Spend{TokensIn: tokensIn}}}
}

func compactFrameOrQuiet(t *testing.T, f *compactFixture, answer contracts.Event) bool {
	t.Helper()
	select {
	case event := <-f.toBridge:
		if event.Body.Type() != contracts.EventCompact {
			t.Fatalf("frame = %+v, want a compaction request", event)
		}
		f.from <- answer
		return true
	case <-time.After(quietWindow):
		return false
	}
}

func waitEmitted(t *testing.T, f *compactFixture, kind contracts.EventType) contracts.Event {
	t.Helper()
	awaitSignal(t, f.seen, fmt.Sprintf("a %s event is emitted", kind), func() bool {
		return len(f.emittedOf(kind)) > 0
	})
	events := f.emittedOf(kind)
	return events[len(events)-1]
}

func measuredAnswer(t *testing.T, after int) contracts.Event {
	t.Helper()
	return mustAnswer(t, backend.CompactResult{TokensAfter: after, TokensMeasured: true, Note: "compacté"})
}

func mustAnswer(t *testing.T, result backend.CompactResult) contracts.Event {
	t.Helper()
	return contracts.Event{Body: compactwire.Result("", result)}
}

func TestCompactionIsNotRunningWhenItsEndIsAnnounced(t *testing.T) {
	f := newCompactFixture(t, compactPolicy(t, 92))
	askCompaction(t, f.driver)
	if req := nextFrame(t, f); req.Body.Type() != contracts.EventCompact {
		t.Fatalf("frame = %+v, want the compaction request", req)
	}
	f.from <- measuredAnswer(t, 4_000)
	awaitCompactionDone(t, f)
	if f.compactionRunningAtEnd() {
		t.Fatal("the compaction still counted as running when its end was announced")
	}
}

func TestCompactionNeverOverlapsATurn(t *testing.T) {
	f := newCompactFixture(t, compactPolicy(t, 92))
	mustPush(t, f.driver.Backlog, backlog.Item{Event: contracts.Event{Body: contracts.InputEvent{Text: "vas-y"}}})
	if in := nextFrame(t, f); in.Body.Type() != contracts.EventInput {
		t.Fatalf("frame = %+v, want the input turn", in)
	}
	askCompaction(t, f.driver)
	expectNoFrame(t, f)
	f.from <- contracts.Event{Body: contracts.ReplyEvent{Text: "fini", Spend: contracts.Spend{TokensIn: 10}}}
	got := nextFrame(t, f)
	compact := eventview.BodyAs[contracts.CompactEvent](got.Body)
	if got.Body.Type() != contracts.EventCompact || compact.Trigger != contracts.TriggerManual {
		t.Fatalf("frame after the turn = %+v, want the queued manual compaction", got)
	}
	f.from <- measuredAnswer(t, 4_000)
	if done := waitEmitted(t, f, contracts.EventCompactionDone); doneOf(t, done).TokensAfter != 4_000 {
		t.Fatalf("compaction_done = %+v, want 4000 measured", done)
	}
}

func TestAutomaticCompactionRunsOnceTheThresholdIsCrossed(t *testing.T) {
	f := newCompactFixture(t, compactPolicy(t, 50))
	openTurn(t, f, 150_000)
	if !compactFrameOrQuiet(t, f, measuredAnswer(t, 20_000)) {
		t.Fatal("no automatic compaction after a turn at 75 percent of the window, threshold 50")
	}
	if done := doneOf(t, waitEmitted(t, f, contracts.EventCompactionDone)); done.Trigger != contracts.TriggerAutomatic || done.TokensAfter != 20_000 {
		t.Fatalf("compaction_done = %+v, want automatic down to 20000", done)
	}
}

func TestBackendWithoutCompactorIsRefusedBeforeAnySend(t *testing.T) {
	gateway := newNoticeGateway()
	f := newConfiguredCompactFixture(t, "cypress", compactPolicy(t, 92), func(needs *driverNeeds) {
		needs.following = followedBy(plugin.GatewaySet{Gateway: gateway})
		needs.operator = fixedLanguageSource(i18n.French)
	})
	askCompaction(t, f.driver)
	failed := waitEmitted(t, f, contracts.EventCompactionFailed)
	got := awaitNotice(t, gateway)
	if got.notice.Code != contracts.CodeCompactUnavailable {
		t.Fatalf("notice code = %v, want %v", got.notice.Code, contracts.CodeCompactUnavailable)
	}
	requireUnavailable(t, failed)
	expectNoFrame(t, f)
}

func TestCompactFailureCodeIsKeptWhenNoGatewayIsLinked(t *testing.T) {
	f := newConfiguredCompactFixture(t, "cypress", compactPolicy(t, 92), func(needs *driverNeeds) {
		needs.operator = fixedLanguageSource(i18n.French)
	})
	askCompaction(t, f.driver)
	failed := waitEmitted(t, f, contracts.EventCompactionFailed)
	requireUnavailable(t, failed)
	expectNoFrame(t, f)
}

func requireUnavailable(t *testing.T, failed contracts.Event) {
	t.Helper()
	payload := failedOf(t, failed)
	if codeOf(payload.Notice) != uint16(contracts.CodeCompactUnavailable) || payload.Reason != "" {
		t.Fatalf("compaction_failed payload = %+v, want code %d without a reason", payload, contracts.CodeCompactUnavailable)
	}
}

func TestNoPortAnswerFailsTheCompaction(t *testing.T) {
	f := newCompactFixture(t, compactPolicy(t, 92))
	askCompaction(t, f.driver)
	if got := nextFrame(t, f); got.Body.Type() != contracts.EventCompact {
		t.Fatalf("frame = %+v, want a compaction request", got)
	}
	f.from <- contracts.Event{Body: compactwire.NoPort("")}
	waitEmitted(t, f, contracts.EventCompactionFailed)
}

func TestAbortedTurnDoesNotReuseThePreviousReading(t *testing.T) {
	f := newCompactFixture(t, compactPolicy(t, 50))
	f.percent.Store(0)
	openTurn(t, f, 150_000)
	expectNoFrame(t, f)
	f.percent.Store(50)
	mustPush(t, f.driver.Backlog, backlog.Item{Event: contracts.Event{Body: contracts.InputEvent{Text: "tour coupé"}}})
	if in := nextFrame(t, f); in.Body.Type() != contracts.EventInput {
		t.Fatalf("frame = %+v, want the input turn", in)
	}
	f.link.HangUp()
	expectNoFrame(t, f)
	if started := f.emittedOf(contracts.EventCompactionStarted); len(started) != 0 {
		t.Fatalf("an aborted turn started a compaction on the reading of the previous turn: %+v", started)
	}
}

func TestAutomaticCompactionStillAboveThresholdSaysSoInFrench(t *testing.T) {
	f := newConfiguredCompactFixture(t, backendfixture.Kind, compactPolicy(t, 50), func(needs *driverNeeds) {
		needs.operator = fixedLanguageSource(i18n.French)
	})
	openTurn(t, f, 150_000)
	if !compactFrameOrQuiet(t, f, measuredAnswer(t, 150_000)) {
		t.Fatal("automatic compaction did not run")
	}
	want := "compaction automatique sans effet : le contexte reste au-dessus de 50 %, pas de nouvelle tentative avant qu'il repasse sous le seuil"
	awaitSignal(t, f.seen, fmt.Sprintf("the status %q is emitted", want), func() bool {
		return slices.ContainsFunc(f.emittedOf(contracts.EventStatus), func(status contracts.Event) bool {
			return eventview.Of(status).Text == want
		})
	})
}
