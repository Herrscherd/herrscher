package host

import (
	"github.com/Herrscherd/herrscher/core/modelcatalog"
	"github.com/Herrscherd/herrscher/core/otelexport"
)

func (t *sessionTable) telemetryExporter() otelexport.Exporter {
	if t == nil {
		return otelexport.Exporter{}
	}
	return t.telemetry
}

func (d *live.Session) modelNow() modelcatalog.Terms {
	if d.terms == nil {
		return modelcatalog.Terms{}
	}
	return d.terms()
}
