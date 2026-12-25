package host

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher-contracts/protocol"
	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/compactwire"
	"github.com/Herrscherd/herrscher/core/contextwindow"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/session/compaction"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/transcripts"
	"github.com/Herrscherd/herrscher/core/modelcatalog"
)

const quietWindow = 150 * time.Millisecond

type compactFixture struct {
	driver            *sessionDriver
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
			if event.T == compactwire.EventRequest {
				f.mu.Lock()
				f.callID = event.Who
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
			if slices.Contains([]string{compactwire.EventProgress, compactwire.EventResult, compactwire.EventError}, event.T) {
				f.mu.Lock()
				event.Who = f.callID
				f.mu.Unlock()
			}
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
	if event.T == eventwire.EventCompactionDone {
		f.endedWhileRunning = f.driver.compaction.Running()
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

func (f *compactFixture) emittedOf(kind string) []contracts.Event {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []contracts.Event
	for index := range f.emitted {
		if f.emitted[index].T == kind {
			out = append(out, f.emitted[index])
		}
	}
	return out
}

func newCompactFixture(t *testing.T, vendor string, policy *compaction.Policy) *compactFixture {
	t.Helper()
	return newConfiguredCompactFixture(t, vendor, policy, func(*sessionDriver) {})
}

func newConfiguredCompactFixture(t *testing.T, vendor string, policy *compaction.Policy, configure func(*sessionDriver)) *compactFixture {
	t.Helper()
	t.Setenv(contextwindow.EnvVar(), "")
	f := &compactFixture{toBridge: make(chan contracts.Event, 16), from: make(chan contracts.Event, 16), seen: make(chan struct{}, 64)}
	raw := make(chan contracts.Event, 16)
	bridgeIn := make(chan contracts.Event, 16)
	f.driver = newSessionDriver(clitext.NewMessages(), "s1", nil, raw, bridgeIn, io.Discard)
	f.driver.terms = func() modelcatalog.Terms { return modelcatalog.Terms{Vendor: vendor} }
	f.driver.emitTap = f.tap
	configure(f.driver)
	f.percent.Store(int32(policy.PercentFor(nil)))
	f.driver.compactWith(policy, func() int { return int(f.percent.Load()) })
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
		f.driver.run(ctx)
	}()
	return f
}

func compactSettings(percent int, names ...string) compaction.Settings {
	return compaction.Settings{
		Messages: clitext.NewMessages(),
		Percent:  new(percent),
		Stack:    names,
		Backends: []contracts.Plugin{{Manifest: contracts.Manifest{
			Kind:         backendfixture.Kind,
			Category:     contracts.CategoryBackend,
			Capabilities: contracts.Capabilities{Compactor: true, HistoryEditor: true},
		}}},
		Getenv: func(string) string { return "" },
		Warn:   func(error, clitext.Key, map[string]any) {},
	}
}

func withStage(settings compaction.Settings, name string, stage contracts.Compactor) compaction.Settings {
	settings.Compactors = append(settings.Compactors, contracts.Plugin{
		Manifest:  contracts.Manifest{Kind: name, Category: contracts.CategoryCompactor},
		Compactor: func(context.Context, contracts.PluginConfig) (contracts.Compactor, error) { return stage, nil },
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

func askCompaction(t *testing.T, d *sessionDriver, instruction string) {
	t.Helper()
	joined, err := d.compaction.Request(instruction, func() bool {
		return d.enqueue(queued{ev: contracts.Event{T: eventwire.EventCompactNow}}) == nil
	})
	if err != nil || joined {
		t.Fatalf("compaction request = joined %t, %v, want it queued", joined, err)
	}
}

func unavailableCompaction(t *testing.T) compaction.Failure {
	t.Helper()
	return failedCompaction(t, eventwire.CompactionFailure{Trigger: contracts.TriggerManual, Notice: &contracts.Notice{
		Code: contracts.CodeCompactUnavailable,
		Args: []contracts.Arg{contracts.Text("Reason", "the turn queue is full")},
	}})
}

func hungUpCompaction(t *testing.T) compaction.Failure {
	t.Helper()
	return failedCompaction(t, eventwire.CompactionFailure{Trigger: contracts.TriggerManual, Reason: eventwire.CompactReasonBridgeGone})
}

func failedCompaction(t *testing.T, payload eventwire.CompactionFailure) compaction.Failure {
	t.Helper()
	return compaction.Failure{
		Event:  compactionFailedEvent(t, payload),
		Bare:   compactionFailedEvent(t, eventwire.CompactionFailure{Trigger: payload.Trigger}),
		Notice: payload.Notice,
	}
}

func compactionDoneEvent(t *testing.T, note string, tokens int) contracts.Event {
	t.Helper()
	value, err := protocol.EncodeCompactionDone(eventwire.CompactionDone{Trigger: contracts.TriggerManual})
	if err != nil {
		t.Fatalf("EncodeCompactionDone: %v", err)
	}
	return contracts.Event{T: eventwire.EventCompactionDone, Value: value, Text: note, Tokens: tokens}
}

func compactionFailedEvent(t *testing.T, payload eventwire.CompactionFailure) contracts.Event {
	t.Helper()
	value, err := protocol.EncodeCompactionFailure(payload)
	if err != nil {
		t.Fatalf("EncodeCompactionFailure: %v", err)
	}
	return contracts.Event{T: eventwire.EventCompactionFailed, Value: value}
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
	mustPush(t, f.driver.queue, queued{ev: contracts.Event{T: eventwire.EventInput, Text: "vas-y"}})
	if in := nextFrame(t, f); in.T != eventwire.EventInput {
		t.Fatalf("frame = %+v, want the input turn", in)
	}
	f.from <- contracts.Event{T: eventwire.EventReply, Text: "fini", Done: true, TokensIn: tokensIn}
}

func compactFrameOrQuiet(t *testing.T, f *compactFixture, answer contracts.Event) bool {
	t.Helper()
	select {
	case event := <-f.toBridge:
		if event.T != compactwire.EventRequest {
			t.Fatalf("frame = %+v, want a compaction request", event)
		}
		f.from <- answer
		return true
	case <-time.After(quietWindow):
		return false
	}
}

func waitEmitted(t *testing.T, f *compactFixture, kind string) contracts.Event {
	t.Helper()
	awaitSignal(t, f.seen, fmt.Sprintf("a %s event is emitted", kind), func() bool {
		return len(f.emittedOf(kind)) > 0
	})
	events := f.emittedOf(kind)
	return events[len(events)-1]
}

func measuredAnswer(t *testing.T, after int) contracts.Event {
	t.Helper()
	return mustAnswer(t, contracts.CompactResult{TokensAfter: after, TokensMeasured: true, Note: "compacté"})
}

func mustAnswer(t *testing.T, result contracts.CompactResult) contracts.Event {
	t.Helper()
	frame, err := compactwire.Result(result)
	if err != nil {
		t.Fatalf("compactwire.Result: %v", err)
	}
	return frame
}

func TestCompactionIsNotRunningWhenItsEndIsAnnounced(t *testing.T) {
	f := newCompactFixture(t, backendfixture.Kind, compactPolicy(t, 92))
	askCompaction(t, f.driver, "")
	if req := nextFrame(t, f); req.T != compactwire.EventRequest {
		t.Fatalf("frame = %+v, want the compaction request", req)
	}
	f.from <- measuredAnswer(t, 4_000)
	awaitCompactionDone(t, f)
	if f.compactionRunningAtEnd() {
		t.Fatal("the compaction still counted as running when its end was announced")
	}
}

func TestCompactionNeverOverlapsATurn(t *testing.T) {
	f := newCompactFixture(t, backendfixture.Kind, compactPolicy(t, 92))
	mustPush(t, f.driver.queue, queued{ev: contracts.Event{T: eventwire.EventInput, Text: "vas-y"}})
	if in := nextFrame(t, f); in.T != eventwire.EventInput {
		t.Fatalf("frame = %+v, want the input turn", in)
	}
	askCompaction(t, f.driver, "")
	expectNoFrame(t, f)
	f.from <- contracts.Event{T: eventwire.EventReply, Text: "fini", Done: true, TokensIn: 10}
	if got := nextFrame(t, f); got.T != compactwire.EventRequest || got.Value != contracts.TriggerManual.String() {
		t.Fatalf("frame after the turn = %+v, want the queued manual compaction", got)
	}
	f.from <- measuredAnswer(t, 4_000)
	if done := waitEmitted(t, f, eventwire.EventCompactionDone); done.Tokens != 4_000 {
		t.Fatalf("compaction_done = %+v, want 4000 measured", done)
	}
}

func TestAutomaticCompactionRunsOnceTheThresholdIsCrossed(t *testing.T) {
	f := newCompactFixture(t, backendfixture.Kind, compactPolicy(t, 50))
	openTurn(t, f, 150_000)
	if !compactFrameOrQuiet(t, f, measuredAnswer(t, 20_000)) {
		t.Fatal("no automatic compaction after a turn at 75 percent of the window, threshold 50")
	}
	if done := waitEmitted(t, f, eventwire.EventCompactionDone); decodeDone(t, done).Trigger != contracts.TriggerAutomatic || done.Tokens != 20_000 {
		t.Fatalf("compaction_done = %+v, want automatic down to 20000", done)
	}
}

func TestBackendWithoutCompactorIsRefusedBeforeAnySend(t *testing.T) {
	gateway := newNoticeGateway()
	f := newConfiguredCompactFixture(t, "cypress", compactPolicy(t, 92), func(d *sessionDriver) {
		listenTo(d, contracts.GatewaySet{Gateway: gateway})
		d.operator = fixedLanguageSource(i18n.French)
	})
	askCompaction(t, f.driver, "")
	failed := waitEmitted(t, f, eventwire.EventCompactionFailed)
	got := awaitNotice(t, gateway)
	if got.notice.Code != contracts.CodeCompactUnavailable {
		t.Fatalf("notice code = %v, want %v", got.notice.Code, contracts.CodeCompactUnavailable)
	}
	requireFailure(t, failed, contracts.CodeCompactUnavailable, "")
	expectNoFrame(t, f)
}

func TestCompactFailureCodeIsKeptWhenNoGatewayIsLinked(t *testing.T) {
	f := newConfiguredCompactFixture(t, "cypress", compactPolicy(t, 92), func(d *sessionDriver) {
		d.operator = fixedLanguageSource(i18n.French)
	})
	askCompaction(t, f.driver, "")
	failed := waitEmitted(t, f, eventwire.EventCompactionFailed)
	requireFailure(t, failed, contracts.CodeCompactUnavailable, "")
	expectNoFrame(t, f)
}

func requireFailure(t *testing.T, failed contracts.Event, code contracts.Code, reason string) {
	t.Helper()
	payload, err := eventwire.DecodeCompactionFailure(failed.Value)
	if err != nil {
		t.Fatalf("compaction_failed value = %q, want a payload: %v", failed.Value, err)
	}
	if codeOf(payload.Notice) != uint16(code) || payload.Reason != reason {
		t.Fatalf("compaction_failed payload = %+v, want code %d and reason %q", payload, code, reason)
	}
}

func TestNoPortAnswerFailsTheCompaction(t *testing.T) {
	f := newCompactFixture(t, backendfixture.Kind, compactPolicy(t, 92))
	askCompaction(t, f.driver, "")
	if got := nextFrame(t, f); got.T != compactwire.EventRequest {
		t.Fatalf("frame = %+v, want a compaction request", got)
	}
	f.from <- compactwire.NoPort()
	waitEmitted(t, f, eventwire.EventCompactionFailed)
}

func TestAbortedTurnDoesNotReuseThePreviousReading(t *testing.T) {
	f := newCompactFixture(t, backendfixture.Kind, compactPolicy(t, 50))
	f.percent.Store(0)
	openTurn(t, f, 150_000)
	expectNoFrame(t, f)
	f.percent.Store(50)
	mustPush(t, f.driver.queue, queued{ev: contracts.Event{T: eventwire.EventInput, Text: "tour coupé"}})
	if in := nextFrame(t, f); in.T != eventwire.EventInput {
		t.Fatalf("frame = %+v, want the input turn", in)
	}
	f.driver.link.HangUp()
	expectNoFrame(t, f)
	if started := f.emittedOf(eventwire.EventCompactionStarted); len(started) != 0 {
		t.Fatalf("an aborted turn started a compaction on the reading of the previous turn: %+v", started)
	}
}

func TestSessionInfosCarryTheResolvedWindowPerVendor(t *testing.T) {
	st, err := state.LoadState(filepath.Join(t.TempDir(), "state.json"))
	if err != nil {
		t.Fatalf("LoadState: %v", err)
	}
	if err = st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "otherkindA", ChannelID: "c1", Vendor: "otherkind"}, nil); err != nil {
		t.Fatalf("AddSession: %v", err)
	}
	if err = st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "banyanA", ChannelID: "c2", Vendor: backendfixture.Kind}, nil); err != nil {
		t.Fatalf("AddSession: %v", err)
	}
	settings := compactSettings(50)
	settings.ContextLimits = map[string]int{"otherkind": 400_000}
	policy := policyOf(t, settings)
	infos := sessionInfos(t.Context(), st, t.TempDir(), transcripts.NewCache(discardLogger()), nil, policy, knownTermsOfSessions(nil))
	byName := make(map[string]contracts.SessionInfo, len(infos))
	for _, info := range infos {
		byName[info.Name] = info
	}
	if got := byName["otherkindA"].ContextWindow; got != 400_000 {
		t.Fatalf("cedar session ContextWindow = %d, want the table's 400000", got)
	}
	if got := byName["banyanA"].ContextWindow; got != 200_000 {
		t.Fatalf("banyan session ContextWindow = %d, want the built-in 200000", got)
	}
	if got := byName["otherkindA"].AutoCompactPercent; got != 50 {
		t.Fatalf("cedar session AutoCompactPercent = %d, want 50", got)
	}
	raw, err := json.Marshal(infos)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if !strings.Contains(string(raw), `"ContextWindow":400000`) {
		t.Fatalf("session info wire JSON lacks the window: %s", raw)
	}
}

func TestSessionInfosUseTheResolvedModelWindow(t *testing.T) {
	st, err := state.LoadState(filepath.Join(t.TempDir(), "state.json"))
	if err != nil {
		t.Fatalf("LoadState: %v", err)
	}
	if err = st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "banyanLong", ChannelID: "c3", Vendor: backendfixture.Kind, ModelID: "banyan-long"}, nil); err != nil {
		t.Fatalf("AddSession: %v", err)
	}
	terms := func(session state.Session) modelcatalog.Terms {
		if session.ModelID == "banyan-long" {
			return modelcatalog.Terms{Window: 1_000_000}
		}
		return modelcatalog.Terms{}
	}
	infos := sessionInfos(t.Context(), st, t.TempDir(), transcripts.NewCache(discardLogger()), nil, compactPolicy(t, 50), terms)
	if len(infos) != 1 || infos[0].ContextWindow != 1_000_000 {
		t.Fatalf("ContextWindow = %+v, want the model's 1000000", infos)
	}
}

func TestAutomaticCompactionStillAboveThresholdSaysSoInFrench(t *testing.T) {
	f := newConfiguredCompactFixture(t, backendfixture.Kind, compactPolicy(t, 50), func(d *sessionDriver) {
		d.operator = fixedLanguageSource(i18n.French)
	})
	openTurn(t, f, 150_000)
	if !compactFrameOrQuiet(t, f, measuredAnswer(t, 150_000)) {
		t.Fatal("automatic compaction did not run")
	}
	status := waitEmitted(t, f, eventwire.EventStatus)
	want := "compaction automatique sans effet : le contexte reste au-dessus de 50 %, pas de nouvelle tentative avant qu'il repasse sous le seuil"
	if status.Text != want {
		t.Fatalf("status = %q, want %q", status.Text, want)
	}
}
