//go:build linux

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBackgroundDaemonLogIsCapped(t *testing.T) {
	t.Setenv(daemonLogEnv, "1")
	statePath := filepath.Join(t.TempDir(), "state.json")
	restore, err := captureDaemonLog(statePath)
	if err != nil {
		t.Fatalf("captureDaemonLog: %v", err)
	}
	line := strings.Repeat("d", 99) + "\n"
	fmt.Fprint(os.Stderr, strings.Repeat(line, 2*maxLogFileBytes/len(line)+1))
	if err = restore(); err != nil {
		t.Fatalf("restore stderr: %v", err)
	}

	logPath := filepath.Join(filepath.Dir(statePath), daemonLogFile)
	current, err := os.Stat(logPath)
	if err != nil || current.Size() > maxLogFileBytes {
		t.Fatalf("serve.log = %v, %v; want at most %d bytes", current, err, maxLogFileBytes)
	}
	if _, err := os.Stat(logPath + ".1"); err != nil {
		t.Fatalf("serve.log.1 missing after the daemon overflowed the cap: %v", err)
	}
}
