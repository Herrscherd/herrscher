package host

import (
	"bytes"
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/backend"
	"github.com/Herrscherd/herrscher/core/historywire"
	"github.com/Herrscherd/herrscher/core/internal/control"
	"github.com/Herrscherd/herrscher/core/internal/testsupport/eventview"
)

type frameCommitBackend struct {
	mu        sync.Mutex
	frames    int
	committed int
}

func (b *frameCommitBackend) Respond(_ context.Context, _ contracts.Prompt, onEvent func(backend.Event)) (string, error) {
	onEvent(backend.Event{Kind: "usage", InTokens: 950})
	return "reply", nil
}

func (b *frameCommitBackend) Close() error { return nil }

func (b *frameCommitBackend) ReadHistory(context.Context) (contracts.History, error) {
	return contracts.History{}, nil
}

func (b *frameCommitBackend) PruneHistory(_ context.Context, edits []contracts.HistoryEdit) (contracts.PruneOutcome, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.frames++
	b.committed += len(edits)
	return contracts.PruneOutcome{Edited: len(edits)}, nil
}

func (b *frameCommitBackend) applied() (int, int) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.frames, b.committed
}

type floodStage struct {
	count int
}

func (s floodStage) Compact(ctx context.Context, req backend.CompactRequest, _ func(backend.Event)) (backend.CompactResult, error) {
	_, err := req.History.PruneHistory(ctx, numberedEdits(s.count))
	return backend.CompactResult{}, err
}

func TestSeedRefusesMoreEditsThanOneFrameAndSaysSo(t *testing.T) {
	engine := &frameCommitBackend{}
	var emissions seedEmissions
	reply, err := seedWithStage(t, floodStage{count: historywire.MaxPruneEdits + 1}, engine, time.Minute, &emissions)
	if err != nil || reply != "reply" {
		t.Fatalf("seed = (%q, %v), want the reply the turn produced", reply, err)
	}
	if frames, committed := engine.applied(); frames != 0 || committed != 0 {
		t.Fatalf("backend got %d frames committing %d edits, want none: a compaction that cannot fit one frame must edit nothing", frames, committed)
	}
	kinds := emissions.kinds()
	if !slices.Contains(kinds, contracts.EventCompactionFailed) {
		t.Fatalf("events = %v, want the refused compaction announced as failed", kinds)
	}
	if slices.Contains(kinds, contracts.EventCompactionDone) {
		t.Fatalf("events = %v, a refused compaction must not report itself done", kinds)
	}
}

func TestSeedPrunesTheMaximumOfEditsInOneFrame(t *testing.T) {
	engine := &frameCommitBackend{}
	var emissions seedEmissions
	reply, err := seedWithStage(t, floodStage{count: historywire.MaxPruneEdits}, engine, time.Minute, &emissions)
	if err != nil || reply != "reply" {
		t.Fatalf("seed = (%q, %v), want the reply the turn produced", reply, err)
	}
	if frames, committed := engine.applied(); frames != 1 || committed != historywire.MaxPruneEdits {
		t.Fatalf("backend got %d frames committing %d edits, want one frame with all %d", frames, committed, historywire.MaxPruneEdits)
	}
	if !slices.Contains(emissions.kinds(), contracts.EventCompactionDone) {
		t.Fatalf("events = %v, want the compaction reported as done", emissions.kinds())
	}
}

func TestMaximumPruneFrameFitsTheControlWire(t *testing.T) {
	const callIDWidth = 64
	edits := make([]contracts.HistoryEdit, historywire.MaxPruneEdits)
	for i := range edits {
		edits[i] = contracts.HistoryEdit{CallID: fmt.Sprintf("%0*d", callIDWidth, i), Action: contracts.PruneResult, KeepChars: 9}
	}
	frame, err := historywire.Prune("p1", edits)
	if err != nil {
		t.Fatalf("Prune of %d edits with %d-byte call ids: %v", len(edits), callIDWidth, err)
	}
	var wire bytes.Buffer
	if err := control.WriteEvent(&wire, contracts.Event{Body: frame}); err != nil {
		t.Fatalf("WriteEvent: %v", err)
	}
	t.Logf("%d edits, %d-byte call ids: frame text %d bytes, control line %d bytes", len(edits), callIDWidth, len(frame.Text), wire.Len())
	var read []contracts.Event
	if err := control.ScanEvents(strings.NewReader(wire.String()), func(event contracts.Event) error {
		read = append(read, event)
		return nil
	}); err != nil {
		t.Fatalf("ScanEvents: %v, the frame does not fit the control line", err)
	}
	if len(read) != 1 || eventview.Of(read[0]).Text != frame.Text {
		t.Fatalf("read %d events, want the prune frame back intact", len(read))
	}
}

func TestChunkLimitFrameFitsTheControlWire(t *testing.T) {
	empty, err := historywire.Prune("p1", []contracts.HistoryEdit{{Action: contracts.PruneCall}})
	if err != nil {
		t.Fatalf("Prune with an empty call id: %v", err)
	}
	quotes := strings.Repeat(`"`, (historywire.ChunkLimit-len(empty.Text))/2)
	frame, err := historywire.Prune("p1", []contracts.HistoryEdit{{CallID: quotes, Action: contracts.PruneCall}})
	if err != nil {
		t.Fatalf("Prune of the heaviest frame the chunk limit accepts: %v", err)
	}
	if len(frame.Text) < historywire.ChunkLimit-1 {
		t.Fatalf("frame text takes %d bytes, want it to reach the chunk limit of %d", len(frame.Text), historywire.ChunkLimit)
	}
	var wire bytes.Buffer
	if err := control.WriteEvent(&wire, contracts.Event{Body: frame}); err != nil {
		t.Fatalf("WriteEvent: %v", err)
	}
	lineLen := wire.Len() - len("\n")
	if lineLen <= 256*1024 {
		t.Fatalf("control line takes %d bytes without its newline, want more than 256 KiB, so the test reaches past the default limit", lineLen)
	}
	t.Logf("frame text %d bytes, control line %d bytes", len(frame.Text), wire.Len())
	var read []contracts.Event
	if err := control.ScanEvents(strings.NewReader(wire.String()), func(event contracts.Event) error {
		read = append(read, event)
		return nil
	}); err != nil {
		t.Fatalf("ScanEvents: %v, the heaviest prune frame does not fit the control line", err)
	}
	if len(read) != 1 || eventview.Of(read[0]).Text != frame.Text {
		t.Fatalf("read %d events, want the heaviest prune frame back intact", len(read))
	}
}
