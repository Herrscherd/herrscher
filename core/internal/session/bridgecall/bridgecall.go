// Package bridgecall asks the process that runs an agent for what it does outside its turns: compact
// its context, read or prune its history, measure what was injected in it.
package bridgecall

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"sync/atomic"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/session/bridgelink"
	"github.com/Herrscherd/herrscher/core/localized"
)

const (
	// CompactionWait bounds a compaction by the backend itself.
	CompactionWait = 10 * time.Minute
	// HistoryWait bounds one read or one prune of the history.
	HistoryWait = 2 * time.Minute
	// SizesWait bounds a measure of the context.
	SizesWait = 3 * time.Second

	callIDBase = 36
)

var (
	// ErrCompactionTimeout reports a compaction that outlived its wait.
	ErrCompactionTimeout = localized.NewSentinel(clitext.HostFaultCompactionTimeout, "the compaction did not finish in time")
	// ErrHistoryTimeout reports a read or a prune that outlived its wait.
	ErrHistoryTimeout = localized.NewSentinel(clitext.HostFaultHistoryTimeout, "the bridge did not answer a history call in time")
	// ErrTooManyEdits reports a prune refused before it was sent.
	ErrTooManyEdits = localized.NewSentinel(clitext.HostFaultTooManyEdits, "the compaction would edit too many tool calls at once and edits none of them")
	// ErrContextBusy reports a measure the bridge did not answer in time.
	ErrContextBusy = localized.NewSentinel(clitext.HostFaultContextBusy, "the session is busy: its context was not read in time")
)

// Waits is how long each kind of call may last. A zero wait takes its default.
type Waits struct {
	Compaction time.Duration
	History    time.Duration
	Sizes      time.Duration
}

func (w Waits) orDefaults() Waits {
	return Waits{
		Compaction: orDefault(w.Compaction, CompactionWait),
		History:    orDefault(w.History, HistoryWait),
		Sizes:      orDefault(w.Sizes, SizesWait),
	}
}

func orDefault(wait, fallback time.Duration) time.Duration {
	if wait == 0 {
		return fallback
	}
	return wait
}

// Needs is what the calls of one session rely on. GiveUp runs when a compaction or a history call the
// bridge has received is given up.
type Needs struct {
	Link   *bridgelink.Link
	GiveUp func()
	Waits  Waits
}

// Calls sends the calls of one session. It is safe for concurrent use.
type Calls struct {
	link   *bridgelink.Link
	giveUp func()
	waits  Waits
	sent   atomic.Uint64
}

// New returns the calls of a session.
func New(needs Needs) *Calls {
	return &Calls{link: needs.Link, giveUp: needs.GiveUp, waits: needs.Waits.orDefaults()}
}

func (c *Calls) nextID() string {
	return strconv.FormatUint(c.sent.Add(1), callIDBase)
}

func endedBy(timeout error) func(context.Context) error {
	return func(ctx context.Context) error {
		if errors.Is(context.Cause(ctx), timeout) {
			return fmt.Errorf("%w: %w", timeout, ctx.Err())
		}
		return ctx.Err()
	}
}

var _ contracts.HistoryEditor = (*Calls)(nil)
