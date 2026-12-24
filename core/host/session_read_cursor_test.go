package host

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/internal/atomicfile"
)

const (
	cursorKindA = "cursor-a"
	cursorKindB = "cursor-b"
)

var errCursorWrite = errors.New("state write refused")

type readCall struct {
	channel string
	after   string
}

type cursorReader struct {
	contracts.ChannelReader

	mu      sync.Mutex
	calls   []readCall
	batches [][]contracts.Message
	stopAt  int
	cancel  context.CancelFunc
}

func (r *cursorReader) Read(_ context.Context, channel string, _ int, after string) ([]contracts.Message, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.calls = append(r.calls, readCall{channel: channel, after: after})
	if len(r.calls) == r.stopAt {
		r.cancel()
	}
	if len(r.batches) == 0 {
		return nil, nil
	}
	batch := r.batches[0]
	r.batches = r.batches[1:]
	return batch, nil
}

func (r *cursorReader) DefaultChannel() string { return "HOME" }

func (r *cursorReader) readCalls() []readCall {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]readCall(nil), r.calls...)
}

func newCursorReader(stopAt int, cancel context.CancelFunc, batches ...[]contracts.Message) *cursorReader {
	return &cursorReader{batches: batches, stopAt: stopAt, cancel: cancel}
}

func cursorState(t *testing.T, write func(string, []byte, os.FileMode) error) *state.State {
	t.Helper()
	path := filepath.Join(t.TempDir(), "state.json")
	var st *state.State
	if write == nil {
		st = state.NewState(path)
	} else {
		st = state.NewStateWith(path, write)
	}
	if err := st.AddSessionInSlot(state.Session{
		Name:      "alpha",
		ChannelID: "HOME",
		Gateways:  []string{cursorKindA, cursorKindB},
		Salons:    map[string]string{cursorKindA: "S1", cursorKindB: "S2"},
	}, nil); err != nil {
		t.Fatal(err)
	}
	return st
}

func cursorDriver(st *state.State, warnings *bytes.Buffer) *sessionDriver {
	driver := newSessionDriver(clitext.NewMessages(), nil, "alpha", nil, nil, nil, warnings)
	driver.cursorStore = st
	return driver
}

func TestARestartResumesEachChannelFromItsOwnCursor(t *testing.T) {
	st := cursorState(t, nil)
	if ok, err := st.SetReadCursor("alpha", cursorKindA, "S1", "m5"); err != nil || !ok {
		t.Fatalf("seeding S1: %v, %v", ok, err)
	}
	if ok, err := st.SetReadCursor("alpha", cursorKindB, "S2", "m9"); err != nil || !ok {
		t.Fatalf("seeding S2: %v, %v", ok, err)
	}
	restarted := cursorDriver(st, &bytes.Buffer{})
	for _, tc := range []struct {
		kind, channel, want string
	}{
		{cursorKindA, "S1", "m5"},
		{cursorKindB, "S2", "m9"},
	} {
		ctx, cancel := context.WithCancel(context.Background())
		reader := newCursorReader(1, cancel)
		restarted.poll(ctx, pollKey{reader: reader, channel: tc.channel, pinned: true}, tc.kind, restarted.newReadLedger(tc.kind, pollKey{reader: reader, channel: tc.channel, pinned: true}))
		cancel()
		got := reader.readCalls()
		if len(got) != 1 || got[0] != (readCall{channel: tc.channel, after: tc.want}) {
			t.Fatalf("after restart, %s read %v, want one read of %s after %s", tc.channel, got, tc.channel, tc.want)
		}
	}
}

func TestAFirstFollowStartsAtTheLatestMessageAndKeepsIt(t *testing.T) {
	st := cursorState(t, nil)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	reader := newCursorReader(2, cancel, []contracts.Message{{ID: "m7", AuthorName: "Shan", AuthorID: "u1", Content: "old"}})
	driver := cursorDriver(st, &bytes.Buffer{})
	driver.poll(ctx, pollKey{reader: reader, channel: "S1", pinned: true}, cursorKindA, driver.newReadLedger(cursorKindA, pollKey{reader: reader, channel: "S1", pinned: true}))
	got := reader.readCalls()
	if len(got) != 2 || got[0] != (readCall{channel: "S1", after: ""}) || got[1] != (readCall{channel: "S1", after: "m7"}) {
		t.Fatalf("a first follow read %v, want the latest message found then reads after m7", got)
	}
	if saved, ok := st.ReadCursor("alpha", cursorKindA, "S1"); !ok || saved != "m7" {
		t.Fatalf("saved cursor = %q (found %v), want m7 kept for the next restart", saved, ok)
	}
}

func TestTheCursorDoesNotMoveWhileAForwardedMessageIsQueued(t *testing.T) {
	st := cursorState(t, nil)
	if ok, err := st.SetReadCursor("alpha", cursorKindA, "S1", "m5"); err != nil || !ok {
		t.Fatalf("seeding S1: %v, %v", ok, err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	reader := newCursorReader(2, cancel, []contracts.Message{{ID: "m6", AuthorName: "Shan", AuthorID: "u1", Content: "oui"}})
	driver := cursorDriver(st, &bytes.Buffer{})
	driver.poll(ctx, pollKey{reader: reader, channel: "S1", pinned: true}, cursorKindA, driver.newReadLedger(cursorKindA, pollKey{reader: reader, channel: "S1", pinned: true}))
	if saved, _ := st.ReadCursor("alpha", cursorKindA, "S1"); saved != "m5" {
		t.Fatalf("saved cursor = %q while the forwarded message is queued, want m5 until it settles", saved)
	}
	if driver.queue.pending() != 1 {
		t.Fatalf("queued %d messages, want the one read from the salon", driver.queue.pending())
	}
}

func TestARefusedCursorWriteWarnsAndKeepsReading(t *testing.T) {
	refusing := false
	st := cursorState(t, func(name string, data []byte, perm os.FileMode) error {
		if refusing {
			return errCursorWrite
		}
		return atomicfile.Write(name, data, perm)
	})
	refusing = true
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var warnings bytes.Buffer
	reader := newCursorReader(2, cancel, []contracts.Message{{ID: "m7", AuthorName: "Shan", AuthorID: "u1", Content: "old"}})
	driver := cursorDriver(st, &warnings)
	driver.poll(ctx, pollKey{reader: reader, channel: "S1", pinned: true}, cursorKindA, driver.newReadLedger(cursorKindA, pollKey{reader: reader, channel: "S1", pinned: true}))
	if got := reader.readCalls(); len(got) != 2 || got[1].after != "m7" {
		t.Fatalf("a refused write stopped the poller: reads %v, want the reading to go on after m7", got)
	}
	if !strings.Contains(warnings.String(), "alpha") {
		t.Fatalf("warnings = %q, want the refused write named to the operator", warnings.String())
	}
}
