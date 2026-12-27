// Package sshtest stands a scripted ssh in for the installed one.
package sshtest

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

const scriptMode = 0o700

// Install puts an ssh that runs the shell lines of body ahead of the real one on PATH for the rest of tb. It answers a version request itself, and skips tb on Windows, where the script cannot run.
func Install(tb testing.TB, body string) {
	tb.Helper()
	if runtime.GOOS == "windows" {
		tb.Skip("the fake ssh is a shell script")
	}
	dir := tb.TempDir()
	script := "#!/bin/sh\nif [ \"$1\" = \"-V\" ]; then echo OpenSSH_10.6p2 >&2; exit 0; fi\n" + body + "\n"
	path := filepath.Join(dir, "ssh")
	if err := os.WriteFile(path, []byte(script), scriptMode); err != nil {
		tb.Fatal(err)
	}
	tb.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
}
