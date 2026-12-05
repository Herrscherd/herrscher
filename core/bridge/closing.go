package bridge

import (
	"io"
	"log/slog"
)

func closeAndWarn(log *slog.Logger, c io.Closer) {
	if err := c.Close(); err != nil {
		log.Warn("close failed", "err", err)
	}
}
