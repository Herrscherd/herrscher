package bridge

import (
	"io"
	"log/slog"

	"github.com/Herrscherd/herrscher/core/internal/obs"
)

func testLogger() *slog.Logger {
	return obs.NewLogger(io.Discard, slog.LevelDebug)
}

func testMessages() *bridgeMessages {
	return newBridgeMessages(testLogger())
}
