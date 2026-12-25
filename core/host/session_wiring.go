package host

import (
	"context"

	"github.com/Herrscherd/herrscher/core/modelcatalog"
)

func (t *sessionTable) attachTelemetry(driver *sessionDriver) {
	if t == nil {
		return
	}
	driver.telemetry = t.telemetry
}

func (d *sessionDriver) awaitTurnRelease(ctx context.Context) {
	select {
	case d.turn <- struct{}{}:
		<-d.turn
	case <-ctx.Done():
	}
}

func (d *sessionDriver) modelNow() modelcatalog.Terms {
	if d.terms == nil {
		return modelcatalog.Terms{}
	}
	return d.terms()
}
