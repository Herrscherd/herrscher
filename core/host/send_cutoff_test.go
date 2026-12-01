package host

import (
	"context"
	"io"
	"path/filepath"
	"slices"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

type kindedSink struct {
	sinkRecorder

	kind string
}

func (k *kindedSink) Manifest() contracts.Manifest { return contracts.Manifest{Kind: k.kind} }

func (k *kindedSink) emittedKinds() []string {
	k.mu.Lock()
	defer k.mu.Unlock()
	kinds := make([]string, len(k.emitted))
	for idx := range k.emitted {
		kinds[idx] = k.emitted[idx].T
	}
	return kinds
}

func TestADriverSendsNothingToARemovedGatewayButTheEndOfItsTurn(t *testing.T) {
	removed := &kindedSink{kind: "removed"}
	kept := &kindedSink{kind: "kept"}
	notices := newNoticeGateway()
	files := &batchFileGateway{}
	removedSets := []contracts.GatewaySet{{Gateway: removed}, {Gateway: notices}, {Gateway: files}}
	d := newSessionDriver(newHostMessages(), clitext.NewMessages(), "s1", []contracts.GatewaySet{{Gateway: removed}, {Gateway: kept}, {Gateway: notices}}, nil, nil, io.Discard)
	d.sends = &sendCutoff{}
	for _, set := range removedSets {
		d.sends.cutKinds([]string{gatewayKind(set)})
	}
	ctx := context.Background()

	d.fanOut(ctx, contracts.Event{T: eventwire.EventStatus, Text: "late"})
	d.notifyGateways(contracts.Notice{Code: contracts.CodeResumeLost}, nil)
	d.deliverNotice(ctx, noticeDelivery{sink: notices, gateway: contracts.GatewaySet{Gateway: notices}, lang: d.textLanguage(), notice: contracts.Notice{Code: contracts.CodeResumeLost}})
	d.askApproval(ctx, "id1", approval.Request{Tool: "Bash", Subject: "ls"}, time.Now().Add(time.Minute))
	d.sendFileBatch(ctx, 0, contracts.GatewaySet{Gateway: files}, files, outboundFiles(t, t.TempDir(), 1))
	d.fanOut(ctx, contracts.Event{T: eventwire.EventAbandoned})

	if got := removed.emittedKinds(); !slices.Equal(got, []string{eventwire.EventAbandoned}) {
		t.Fatalf("the removed gateway received %v, want only the end of the turn", got)
	}
	if got := kept.emittedKinds(); !slices.Contains(got, eventwire.EventStatus) || !slices.Contains(got, eventwire.EventAbandoned) {
		t.Fatalf("the kept gateway received %v, want the status and the end of the turn", got)
	}
	if queued := len(d.notices); queued != 0 {
		t.Fatalf("a removed gateway had %d notices queued, want none", queued)
	}
	if delivered := len(notices.delivered); delivered != 0 {
		t.Fatalf("a removed gateway had %d notices delivered, want none", delivered)
	}
	if len(files.batches) != 0 {
		t.Fatalf("a removed gateway was sent files %v, want none", files.batches)
	}
}

func TestRebindingASessionCutsOnlyTheRemovedGatewaysBeforeCancellingIt(t *testing.T) {
	h := testHub(t, &hub{messages: newHostMessages(), cliMessages: clitext.NewMessages(), warnings: io.Discard, teardownGrace: time.Second, live: make(map[string]liveSession)})
	sends := &sendCutoff{}
	removedCutWhenCancelled, keptCutWhenCancelled := false, true
	done := make(chan struct{})
	close(done)
	cancel := func() {
		removedCutWhenCancelled = sends.cuts(contracts.GatewaySet{Gateway: &kindedSink{kind: "removed"}})
		keptCutWhenCancelled = sends.cuts(contracts.GatewaySet{Gateway: &kindedSink{kind: "kept"}})
	}
	h.live["rebound"] = liveSession{sends: sends, gateways: []string{"kept", "removed"}, cancel: cancel, done: done, release: func() {}}

	window, stop := h.newGrace()
	defer stop()
	h.lifecycle.Lock()
	retired := h.retireReboundLocked("rebound", []string{"kept", "added"}, window)
	h.releaseLifecycle()
	h.awaitRetired(window, retired)

	if !removedCutWhenCancelled || keptCutWhenCancelled {
		t.Fatalf("on cancel the removed gateway was cut %v and the kept one %v, want only the removed one cut", removedCutWhenCancelled, keptCutWhenCancelled)
	}
}

func TestClosingASessionMidTurnStillEndsTheTurnOnItsGateway(t *testing.T) {
	reader := &fanRecorder{}
	reader.feed("hello")
	gateway := &kindedSink{kind: "discord"}
	toBridge := make(chan contracts.Event, 4)
	fromBridge := make(chan contracts.Event, 4)
	d := newSessionDriver(newHostMessages(), clitext.NewMessages(), "closing", []contracts.GatewaySet{{Gateway: reader, Reader: reader}, {Gateway: gateway}}, toBridge, fromBridge, io.Discard)
	sends := &sendCutoff{}
	d.sends = sends
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() {
		defer close(done)
		d.run(ctx)
	}()
	if got := <-toBridge; got.T != eventwire.EventInput {
		t.Fatalf("driver wrote %+v, want the turn input", got)
	}
	h := testHub(t, &hub{messages: newHostMessages(), cliMessages: clitext.NewMessages(), warnings: io.Discard, teardownGrace: 5 * time.Second, live: make(map[string]liveSession)})
	h.live["closing"] = liveSession{sends: sends, gateways: []string{"discord"}, cancel: cancel, done: done, release: func() {}}

	window, stop := h.newGrace()
	defer stop()
	h.lifecycle.Lock()
	retired := h.retireLocked("closing", window)
	h.releaseLifecycle()
	h.awaitRetired(window, retired)
	<-done

	if sends.cuts(contracts.GatewaySet{Gateway: gateway}) {
		t.Fatal("closing the session cut its gateway, want close to cut nothing")
	}
	if got := gateway.emittedKinds(); len(got) == 0 || got[len(got)-1] != eventwire.EventAbandoned {
		t.Fatalf("the gateway of a session closed mid-turn received %v, want the turn ended with abandoned", got)
	}
}

func TestAGoneLiveSessionSharesItsSendCutoffWithItsDriver(t *testing.T) {
	st := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	if err := st.AddSession(state.Session{Name: "live", ChannelID: "c1", Incarnation: "live"}); err != nil {
		t.Fatal(err)
	}
	sessions := newSessionTable(newHostMessages(), clitext.NewMessages(), nil, nil)
	h := newHub(st, nil, nil, t.TempDir(), sessionListRegistry(t), nil, newApprovalTable(io.Discard), sessions)
	h.runtime = isolatedRuntimeDir(t)
	h.startBridge = func(state.Session, time.Duration) error { return nil }
	h.stopBridge = func(string) error { return nil }
	t.Cleanup(h.stopLive)

	h.reconcile(t.Context()).await(h)
	driver := awaitRegisteredDriver(t, sessions, "live")
	h.mu.Lock()
	sends := h.live["live"].sends
	h.mu.Unlock()

	if sends == nil || driver.sends != sends {
		t.Fatalf("live entry cutoff %p, driver cutoff %p, want one shared cutoff", sends, driver.sends)
	}
}

func awaitRegisteredDriver(t *testing.T, sessions *sessionTable, name string) *sessionDriver {
	t.Helper()
	deadline := time.After(5 * time.Second)
	for {
		if driver := sessions.lookup(name); driver != nil {
			return driver
		}
		select {
		case <-deadline:
			t.Fatalf("session %s registered no driver", name)
		case <-time.After(5 * time.Millisecond):
		}
	}
}
