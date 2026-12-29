package bridgecall

import (
	"context"
	"errors"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/historywire"
	"github.com/Herrscherd/herrscher/core/internal/session/bridgelink"
)

type accepts func(contracts.EventBody) (bool, error)

// ReadHistory returns the history the backend holds.
func (c *Calls) ReadHistory(ctx context.Context) (contracts.History, error) {
	var collector historywire.Collector
	err := c.askHistory(ctx, contracts.Event{Body: contracts.HistoryReadEvent{CallID: c.nextID()}}, func(body contracts.EventBody) (bool, error) {
		piece, isPiece := body.(contracts.HistoryEvent)
		if !isPiece {
			return false, nil
		}
		return collector.Add(piece)
	})
	if err != nil {
		return contracts.History{}, err
	}
	return collector.History()
}

// PruneHistory applies the edits to the history the backend holds, all of them or none.
func (c *Calls) PruneHistory(ctx context.Context, edits []contracts.HistoryEdit) (contracts.PruneOutcome, error) {
	if err := contracts.ValidateHistoryEdits(edits); err != nil {
		return contracts.PruneOutcome{}, err
	}
	request, err := historywire.Prune(c.nextID(), edits)
	if errors.Is(err, historywire.ErrTooManyEdits) {
		return contracts.PruneOutcome{}, ErrTooManyEdits
	}
	if err != nil {
		return contracts.PruneOutcome{}, err
	}
	var outcome contracts.PruneOutcome
	err = c.askHistory(ctx, contracts.Event{Body: request}, func(body contracts.EventBody) (bool, error) {
		pruned, isPruned := body.(contracts.HistoryPrunedEvent)
		if !isPruned {
			return false, nil
		}
		var decodeErr error
		outcome, decodeErr = historywire.DecodePruned(pruned)
		return true, decodeErr
	})
	return outcome, err
}

func (c *Calls) askHistory(ctx context.Context, request contracts.Event, accept accepts) error {
	return c.link.Exchange(ctx, bridgelink.Call{
		Request:      request,
		Timeout:      c.waits.History,
		TimeoutCause: ErrHistoryTimeout,
		Ended:        endedBy(ErrHistoryTimeout),
		GivenUp:      c.giveUp,
		Answer: func(reply contracts.Event) (bool, error) {
			return historyAnswer(request, reply, accept)
		},
	})
}

func historyAnswer(request, reply contracts.Event, accept accepts) (bool, error) {
	if bridgelink.CallIDOf(reply.Body) != bridgelink.CallIDOf(request.Body) {
		return false, nil
	}
	if failure, isFailure := reply.Body.(contracts.HistoryErrorEvent); isFailure {
		return true, historywire.DecodeFailure(failure)
	}
	return accept(reply.Body)
}
