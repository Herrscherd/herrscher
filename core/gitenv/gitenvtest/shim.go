package gitenvtest

import (
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

const (
	shimMode                      fs.FileMode = 0o700
	settingsProbeAnswersNoEntries             = "case \"$*\" in *--show-scope*) exit 1;; *ls-files*--stage*) exit 0;; esac\n"
)

// Shim puts first on the PATH of tb a git that runs the given shell script, after it answered that no setting steers it.
func Shim(tb testing.TB, script string) {
	tb.Helper()
	BareShim(tb, settingsProbeAnswersNoEntries+script)
}

// BareShim puts first on the PATH of tb a git that runs the given shell script for every call, the reading of its settings included.
func BareShim(tb testing.TB, script string) {
	tb.Helper()
	shims := tb.TempDir()
	if err := os.WriteFile(filepath.Join(shims, "git"), []byte("#!/bin/sh\n"+script), shimMode); err != nil {
		tb.Fatal(err)
	}
	tb.Setenv("PATH", shims+string(os.PathListSeparator)+os.Getenv("PATH"))
}
