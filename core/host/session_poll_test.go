package host

import (
	"context"
	"sync"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/session/readledger"
)

type salonReader struct {
	contracts.ChannelReader

	home   string
	mu     sync.Mutex
	reads  []string
	script [][]contracts.Message
}

func (r *salonReader) Read(_ context.Context, channel string, _ int, _ string) ([]contracts.Message, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.reads = append(r.reads, channel)
	if len(r.script) == 0 {
		return nil, nil
	}
	batch := r.script[0]
	r.script = r.script[1:]
	return batch, nil
}

func (r *salonReader) DefaultChannel() string { return r.home }

func (r *salonReader) readChannels() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]string(nil), r.reads...)
}

func TestAFollowedGatewayPollerReadsItsSalon(t *testing.T) {
	for _, shared := range []string{"", "C0"} {
		driver := newSessionDriver(clitext.NewMessages(), "alpha", nil, nil, nil, nil)
		driver.channel = shared
		ctx, cancel := context.WithCancel(context.Background())
		reader := &salonReader{home: "HOME"}
		cancelOnRead := &cancellingReader{salonReader: reader, cancel: cancel}
		gateway := contracts.GatewaySet{Gateway: kindedGateway{kind: followProbeKind}, Reader: cancelOnRead}
		driver.bind([]contracts.GatewaySet{gateway}, nil, map[string]string{followProbeKind: "S1"})
		driver.poll(ctx, pollKey{reader: cancelOnRead, channel: "S1"}, followProbeKind, driver.newReadLedger(followProbeKind, pollKey{reader: cancelOnRead, channel: "S1"}))
		if got := reader.readChannels(); len(got) != 1 || got[0] != "S1" {
			t.Fatalf("shared channel %q: the poller of a followed gateway read %v, want [S1] the salon the replies are typed in", shared, got)
		}
	}
}

type cancellingReader struct {
	*salonReader

	cancel context.CancelFunc
}

func (r *cancellingReader) Read(ctx context.Context, channel string, n int, after string) ([]contracts.Message, error) {
	defer r.cancel()
	return r.salonReader.Read(ctx, channel, n, after)
}

func (r *cancellingReader) DefaultChannel() string { return r.salonReader.DefaultChannel() }

func TestAFollowedGatewayPollerIsKeyedBySalon(t *testing.T) {
	driver := newSessionDriver(clitext.NewMessages(), "alpha", nil, nil, nil, nil)
	reader := &salonReader{home: "HOME"}
	var started []string
	cancelled := 0
	driver.bindMu.Lock()
	driver.startPoll = func(key pollKey, _ string) context.CancelFunc {
		started = append(started, key.channel)
		return func() { cancelled++ }
	}
	driver.bindMu.Unlock()
	gateway := contracts.GatewaySet{Gateway: kindedGateway{kind: followProbeKind}, Reader: reader}

	driver.bind([]contracts.GatewaySet{gateway}, nil, map[string]string{followProbeKind: "S1"})
	driver.bind([]contracts.GatewaySet{gateway}, nil, map[string]string{followProbeKind: "S2"})
	if len(started) != 2 || started[0] != "S1" || started[1] != "S2" || cancelled != 1 {
		t.Fatalf("a salon change started %v with %d cancels, want the poller of S1 replaced by one on S2", started, cancelled)
	}
	driver.bind(nil, nil, nil)
	if cancelled != 2 || len(driver.pollers) != 0 {
		t.Fatalf("after unfollow: %d cancels and %d pollers left, want 2 and 0", cancelled, len(driver.pollers))
	}
}

func TestAReplyTypedInTheSalonReachesTheSession(t *testing.T) {
	driver := newSessionDriver(clitext.NewMessages(), "alpha", nil, nil, nil, nil)
	reader := &salonReader{home: "HOME", script: [][]contracts.Message{nil, {{ID: "m1", AuthorName: "Shan", AuthorID: "u1", Content: "oui"}}}}
	gateway := contracts.GatewaySet{Gateway: kindedGateway{kind: followProbeKind}, Reader: reader}
	driver.bind([]contracts.GatewaySet{gateway}, nil, map[string]string{followProbeKind: "S1"})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan struct{})
	go func() {
		defer close(done)
		driver.poll(ctx, pollKey{reader: reader, channel: "S1"}, followProbeKind, driver.newReadLedger(followProbeKind, pollKey{reader: reader, channel: "S1"}))
	}()
	deadline := time.Now().Add(3 * time.Second)
	for driver.queue.Len() == 0 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	cancel()
	<-done
	item, ok := driver.queue.Take()
	if !ok {
		t.Fatal("the reply typed in the salon did not reach the session queue")
	}
	if item.ev.Text != "oui" || item.origin != (contracts.Conversation{Gateway: followProbeKind, ID: "S1"}) {
		t.Fatalf("queued %q from %+v, want the reply from the salon of the gateway", item.ev.Text, item.origin)
	}
}

func TestPollSubmitsNothingOnceCancelled(t *testing.T) {
	driver := newSessionDriver(clitext.NewMessages(), "alpha", nil, nil, nil, nil)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	batch := []contracts.Message{{ID: "m1", AuthorName: "Shan", AuthorID: "u1", Content: "a"}, {ID: "m2", AuthorName: "Shan", AuthorID: "u1", Content: "b"}}
	_, ok := driver.forwardPolled(ctx, batch, "", contracts.Conversation{Gateway: followProbeKind, ID: "S1"}, &readledger.Ledger{})
	if ok || driver.queue.Len() != 0 {
		t.Fatalf("a cancelled poll queued %d messages (ok=%v), want none", driver.queue.Len(), ok)
	}
}

func TestPollCursorStaysBehindAMessageCancelledBeforeItIsForwarded(t *testing.T) {
	driver := newSessionDriver(clitext.NewMessages(), "alpha", nil, nil, nil, nil)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	batch := []contracts.Message{{ID: "m1", AuthorName: "Shan", AuthorID: "u1", Content: "a"}}
	last, ok := driver.forwardPolled(ctx, batch, "seed", contracts.Conversation{Gateway: followProbeKind, ID: "S1"}, &readledger.Ledger{})
	if ok || last != "seed" {
		t.Fatalf("a cancelled poll moved the cursor to %q (ok=%v), want seed kept", last, ok)
	}
}
