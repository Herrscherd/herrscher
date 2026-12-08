package state

import (
	"io"
	"log/slog"
)

func logFailure(action string, err error) {
	if err != nil {
		slog.Debug("state best-effort step failed", "action", action, "err", err)
	}
}

// CloseLogged closes a handle whose close error changes nothing, logging the failure at debug level.
func CloseLogged(closer io.Closer) {
	logFailure("close", closer.Close())
}
