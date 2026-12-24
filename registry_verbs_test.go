package main

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"filippo.io/age"
	"github.com/Herrscherd/herrscher/core/clitext"
)

func TestVaultExportWithoutDaemonAnswersLikeVaultList(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("HERRSCHER_STATE_DIR", t.TempDir())
	t.Setenv("HERRSCHER_COMMAND_SOCKET", filepath.Join(t.TempDir(), "absent.sock"))
	t.Setenv("HERRSCHER_LANG", "en")
	identity, err := age.GenerateHybridIdentity()
	if err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(t.TempDir(), "backup.age")

	listStdout, listStderr, listErr := runVaultCaptured(t, "list")
	exportStdout, exportStderr, exportErr := runVaultCaptured(t, "export", "--to", identity.Recipient().String(), "--out", out)

	if exitCodeOf(listErr) != exitUsage {
		t.Fatalf("vault list without a daemon: %v, want exit %d", listErr, exitUsage)
	}
	if exitCodeOf(exportErr) != exitCodeOf(listErr) {
		t.Fatalf("vault export --out without a daemon: %v, want the exit of vault list (%d)", exportErr, exitCodeOf(listErr))
	}
	if exportStderr != listStderr || exportStdout != listStdout {
		t.Fatalf("vault export --out without a daemon printed\nstdout %q\nstderr %q\nwant what vault list printed\nstdout %q\nstderr %q", exportStdout, exportStderr, listStdout, listStderr)
	}
	if _, statErr := os.Lstat(out); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("vault export --out without a daemon created %s: %v", out, statErr)
	}
}

func runVaultCaptured(t *testing.T, args ...string) (string, string, error) {
	t.Helper()
	collect := swapStdio(t, "")
	err := runVault(t.Context(), testRuntime(t), testMessages(), clitext.NewMessages(), args)
	stdout, stderr := collect()
	return stdout, stderr, err
}

func exitCodeOf(err error) int {
	var status exitStatusError
	if errors.As(err, &status) {
		return status.code
	}
	return -1
}
