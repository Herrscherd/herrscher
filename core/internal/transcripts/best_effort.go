package transcripts

import (
	"io"
	"log/slog"
)

func closeLogged(closer io.Closer) {
	if err := closer.Close(); err != nil {
		slog.Debug("transcript close failed", "err", err)
	}
}
