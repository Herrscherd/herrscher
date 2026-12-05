package bridge

import (
	"log/slog"
	"sync/atomic"

	"github.com/Herrscherd/herrscher/core/internal/obs"
)

var logger = newSwappableLogger(obs.Stderr(false).With("component", "bridge"))

func newSwappableLogger(initial *slog.Logger) *atomic.Pointer[slog.Logger] {
	var ref atomic.Pointer[slog.Logger]
	ref.Store(initial)
	return &ref
}

func currentLogger() *slog.Logger {
	return logger.Load()
}

func swapLogger(next *slog.Logger) *slog.Logger {
	return logger.Swap(next)
}
