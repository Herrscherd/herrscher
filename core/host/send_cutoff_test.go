package host

import (
	"context"
	"io"
	"path/filepath"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestADriverWhoseSendsAreCutReachesNoGateway(t *testing.T) {
	sink := &sinkRecorder{}
	notices := newNoticeGateway()
	files := &batchFileGateway{}
	d := newSessionDriver(newHostMessages(), clitext.NewMessages(), "s1", []contracts.GatewaySet{{Gateway: sink}, {Gateway: notices}}, nil, nil, io.Discard)
	d.sends = &sendCutoff{}
	d.sends.cutOff()
	ctx := context.Background()

	d.relayEvent(ctx, relayedEvent{gateway: contracts.GatewaySet{Gateway: sink}, event: contracts.Event{T: eventwire.EventStatus, Text: "late"}})
	d.notifyGateways(contracts.Notice{Code: contracts.CodeResumeLost}, nil)
	d.deliverNotice(ctx, noticeDelivery{sink: notices, lang: d.textLanguage(), notice: contracts.Notice{Code: contracts.CodeResumeLost}})
	d.askApproval(ctx, "id1", approval.Request{Tool: "Bash", Subject: "ls"}, time.Now().Add(time.Minute))
	d.sendFileBatch(ctx, 0, contracts.GatewaySet{Gateway: files}, files, outboundFiles(t, t.TempDir(), 1))

	if len(sink.emitted) != 0 || len(sink.posted) != 0 {
		t.Fatalf("a driver whose sends are cut emitted %+v and posted %q, want nothing", sink.emitted, sink.posted)
	}
	if queued := len(d.notices); queued != 0 {
		t.Fatalf("a driver whose sends are cut queued %d notices, want none", queued)
	}
	if delivered := len(notices.delivered); delivered != 0 {
		t.Fatalf("a driver whose sends are cut delivered %d notices, want none", delivered)
	}
	if len(files.batches) != 0 {
		t.Fatalf("a driver whose sends are cut sent files %v, want none", files.batches)
	}
}

func TestRetiringASessionCutsItsSendsBeforeCancellingIt(t *testing.T) {
	h := testHub(t, &hub{messages: newHostMessages(), cliMessages: clitext.NewMessages(), warnings: io.Discard, teardownGrace: time.Second, live: make(map[string]liveSession)})
	sends := &sendCutoff{}
	cutWhenCancelled := false
	done := make(chan struct{})
	close(done)
	h.live["retiring"] = liveSession{sends: sends, cancel: func() { cutWhenCancelled = sends.isCut() }, done: done, release: func() {}}

	window, stop := h.newGrace()
	defer stop()
	h.lifecycle.Lock()
	retired := h.retireLocked("retiring", window)
	h.releaseLifecycle()
	h.awaitRetired(window, retired)

	if !cutWhenCancelled {
		t.Fatal("the retired session was cancelled while it could still send, want its sends cut first")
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
