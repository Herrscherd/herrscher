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
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/gateway"
	"github.com/Herrscherd/herrscher-contracts/plugin"
	"github.com/Herrscherd/herrscher/core/internal/session/audience"
	"github.com/Herrscherd/herrscher/core/internal/session/live"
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
	gateway.ChannelReader

	mu      sync.Mutex
	calls   []readCall
	batches [][]gateway.Message
	stopAt  int
	stopped chan struct{}
}

func (r *cursorReader) Read(ctx context.Context, channel string, _ int, after string) ([]gateway.Message, error) {
	batch, last := r.next(channel, after)
	if last {
		close(r.stopped)
		<-ctx.Done()
		return nil, ctx.Err()
	}
	return batch, nil
}

func (r *cursorReader) next(channel, after string) ([]gateway.Message, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.calls = append(r.calls, readCall{channel: channel, after: after})
	if len(r.calls) == r.stopAt {
		return nil, true
	}
	if len(r.batches) == 0 {
		return nil, false
	}
	batch := r.batches[0]
	r.batches = r.batches[1:]
	return batch, false
}

func (r *cursorReader) DefaultChannel() string { return "HOME" }

func (r *cursorReader) readCalls() []readCall {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]readCall(nil), r.calls...)
}

func newCursorReader(stopAt int, batches ...[]gateway.Message) *cursorReader {
	return &cursorReader{batches: batches, stopAt: stopAt, stopped: make(chan struct{})}
}

func readSalon(t *testing.T, driver *live.Session, kind string, reader *cursorReader) {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	gatewaySet := plugin.GatewaySet{Gateway: kindedGateway{kind: kind}, Reader: reader}
	driver.Bind(audience.Following{Gateways: []plugin.GatewaySet{gatewaySet}, Salons: map[string]string{kind: readChannel}})
	driver.Salons.Start(ctx)
	awaitStopped(t, reader)
}

func awaitStopped(t *testing.T, reader *cursorReader) {
	t.Helper()
	select {
	case <-reader.stopped:
	case <-time.After(5 * time.Second):
		t.Fatalf("the salon was read %v, want %d reads", reader.readCalls(), reader.stopAt)
	}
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

func cursorDriver(st *state.State, warnings *bytes.Buffer) *live.Session {
	return tappedCursorDriver(st, warnings, nil)
}

func tappedCursorDriver(st *state.State, warnings *bytes.Buffer, publish func(contracts.Event)) *live.Session {
	return testDriver(driverNeeds{name: "alpha", warnings: warnings, cursors: st, publish: publish})
}

func TestAFirstFollowStartsAtTheLatestMessageAndKeepsIt(t *testing.T) {
	st := cursorState(t, nil)
	reader := newCursorReader(2, []gateway.Message{{ID: "m7", AuthorName: "Shan", AuthorID: "u1", Content: "old"}})
	driver := cursorDriver(st, &bytes.Buffer{})
	readSalon(t, driver, cursorKindA, reader)
	got := reader.readCalls()
	if len(got) != 2 || got[0] != (readCall{channel: "S1", after: ""}) || got[1] != (readCall{channel: "S1", after: "m7"}) {
		t.Fatalf("a first follow read %v, want the latest message found then reads after m7", got)
	}
	if saved, ok := st.ReadCursor("alpha", cursorKindA, "S1"); !ok || saved != "m7" {
		t.Fatalf("saved cursor = %q (found %v), want m7 kept for the next restart", saved, ok)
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
	var warnings bytes.Buffer
	reader := newCursorReader(2, []gateway.Message{{ID: "m7", AuthorName: "Shan", AuthorID: "u1", Content: "old"}})
	driver := cursorDriver(st, &warnings)
	readSalon(t, driver, cursorKindA, reader)
	if got := reader.readCalls(); len(got) != 2 || got[1].after != "m7" {
		t.Fatalf("a refused write stopped the poller: reads %v, want the reading to go on after m7", got)
	}
	if !strings.Contains(warnings.String(), "alpha") {
		t.Fatalf("warnings = %q, want the refused write named to the operator", warnings.String())
	}
}
