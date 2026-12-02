package host

import (
	"context"
	"encoding/json"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/probewire"
)

func (d *sessionDriver) sizeContext(ctx context.Context) ([]contracts.InjectedPart, error) {
	request := probewire.Probe(d.nextHistoryCall())
	var sizes []contracts.InjectedPart
	err := d.exchangeWithBridge(ctx, request, func(frame contracts.Event) (bool, error) {
		if frame.T != probewire.EventSizes || frame.Who != request.Who {
			return false, nil
		}
		sizes = frame.Injected
		return true, nil
	})
	return sizes, err
}

func encodeContextSizes(sizes []contracts.InjectedPart) (string, error) {
	raw, err := json.Marshal(sizes)
	if err != nil {
		return "", err
	}
	return string(raw), nil
}
