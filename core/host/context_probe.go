package host

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/probewire"
)

const defaultProbeWait = 3 * time.Second

var errContextBusy = errors.New("the session is busy: its context was not read in time")

func (d *sessionDriver) sizeContext(ctx context.Context) ([]contracts.InjectedPart, error) {
	request := probewire.Probe(d.nextHistoryCall())
	ctx, cancel := context.WithTimeoutCause(ctx, d.probeWait, errContextBusy)
	defer cancel()
	select {
	case d.toBridge <- request:
	case <-d.hangup:
		return nil, errBridgeGone
	case <-ctx.Done():
		return nil, probeEnded(ctx)
	}
	for {
		select {
		case <-ctx.Done():
			return nil, probeEnded(ctx)
		case <-d.hangup:
			return nil, errBridgeGone
		case frame, ok := <-d.from:
			if !ok {
				return nil, errBridgeGone
			}
			if frame.T == probewire.EventSizes && frame.Who == request.Who {
				return frame.Injected, nil
			}
		}
	}
}

func probeEnded(ctx context.Context) error {
	if errors.Is(context.Cause(ctx), errContextBusy) {
		return errContextBusy
	}
	return ctx.Err()
}

func encodeContextSizes(sizes []contracts.InjectedPart) (string, error) {
	raw, err := json.Marshal(sizes)
	if err != nil {
		return "", err
	}
	return string(raw), nil
}
