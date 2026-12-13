package main

import (
	"os"
	"path/filepath"
)

const (
	maxLogFileBytes = 1 << 20
	daemonLogEnv    = "HERRSCHER_DAEMON_LOG"
)

func captureDaemonLog(statePath string) (func() error, error) {
	if os.Getenv(daemonLogEnv) == "" {
		return func() error { return nil }, nil
	}
	return redirectStderrCapped(filepath.Join(filepath.Dir(statePath), daemonLogFile), maxLogFileBytes)
}
