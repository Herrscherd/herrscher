package obs

import (
	"io"
	"log/slog"
)

// CloseRead closes a source that was only read, so a failure loses nothing and is only logged.
func CloseRead(closer io.Closer) {
	LogCleanup(closer.Close())
}

// LogCleanup logs the failure of a cleanup that nothing can act on.
func LogCleanup(err error) {
	LogCleanupTo(slog.Default(), err)
}

// LogCleanupTo is LogCleanup on the given logger.
func LogCleanupTo(logger *slog.Logger, err error) {
	if err != nil {
		logger.Debug("cleanup failed", "err", err)
	}
}

// LogWriteFailure takes the results of a write to a terminal or a stream and logs its failure.
func LogWriteFailure(_ int, err error) {
	LogCleanup(err)
}
