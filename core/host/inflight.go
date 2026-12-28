package host

import (
	"github.com/Herrscherd/herrscher/core/internal/inflight"
	"github.com/Herrscherd/herrscher/core/service"
)

const persistWriteGrace = service.StopPersistGrace

func newPersistWrites() *inflight.Writes {
	return inflight.NewWrites(persistWriteGrace)
}
