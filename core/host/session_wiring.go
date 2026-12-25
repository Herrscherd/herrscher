package host

import (
	"context"

	"github.com/Herrscherd/herrscher/core/otelexport"

	"github.com/Herrscherd/herrscher/core/modelcatalog"
)

func (t *sessionTable) telemetryExporter() otelexport.Exporter {
	if t == nil {
		return otelexport.Exporter{}
	}
	return t.telemetry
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
