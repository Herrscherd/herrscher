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
	d.ensureDemux(ctx)
	request := probewire.Probe(d.nextHistoryCall())
	replies := d.probes.open(request.Who)
	defer d.probes.forget(request.Who)
	var sizes []contracts.InjectedPart
	err := d.exchangeWithBridge(ctx, bridgeCall{
		request: request,
		replies: replies,
		timeout: d.probeWait,
		cause:   errContextBusy,
		ended:   probeEnded,
		answer: func(frame contracts.Event) (bool, error) {
			if frame.T != probewire.EventSizes {
				return false, nil
			}
			sizes = frame.Injected
			return true, nil
		},
	})
	return sizes, err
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
