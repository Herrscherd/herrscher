package state

import (
	"io"
	"log/slog"
)

func logFailure(log *slog.Logger, action string, err error) {
	if err != nil {
		log.Debug("state best-effort step failed", "action", action, "err", err)
	}
}

// CloseLogged closes a handle whose close error changes nothing, logging the failure at debug level through log.
func CloseLogged(log *slog.Logger, closer io.Closer) {
	logFailure(log, "close", closer.Close())
}
