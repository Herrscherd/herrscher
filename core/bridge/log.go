package bridge

import (
	"log/slog"
	"sync/atomic"

	"github.com/Herrscherd/herrscher/core/internal/obs"
)

var activeLogger atomic.Pointer[slog.Logger]

func init() {
	activeLogger.Store(obs.Stderr(false).With("component", "bridge"))
}

func currentLogger() *slog.Logger {
	return activeLogger.Load()
}

func swapLogger(next *slog.Logger) *slog.Logger {
	return activeLogger.Swap(next)
}
