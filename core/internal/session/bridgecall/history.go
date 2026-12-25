package bridgecall

import (
	"context"
	"errors"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/historywire"
	"github.com/Herrscherd/herrscher/core/internal/session/bridgelink"
)

type accepts func(contracts.Event) (bool, error)

// ReadHistory returns the history the backend holds.
func (c *Calls) ReadHistory(ctx context.Context) (contracts.History, error) {
	var collector historywire.Collector
	err := c.askHistory(ctx, historywire.Read(c.nextID()), func(frame contracts.Event) (bool, error) {
		if frame.T != historywire.EventHistory {
			return false, nil
		}
		return collector.Add(frame)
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
	err = c.askHistory(ctx, request, func(frame contracts.Event) (bool, error) {
		if frame.T != historywire.EventPruned {
			return false, nil
		}
		var decodeErr error
		outcome, decodeErr = historywire.DecodePruned(frame)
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
		Answer: func(frame contracts.Event) (bool, error) {
			return historyAnswer(request, frame, accept)
		},
	})
}

func historyAnswer(request, frame contracts.Event, accept accepts) (bool, error) {
	if !historywire.IsFrame(frame.T) || frame.Who != request.Who {
		return false, nil
	}
	if frame.T == historywire.EventError {
		return true, historywire.DecodeFailure(frame)
	}
	return accept(frame)
}
