package condensecmd

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/envx"
)

const exitNotStartedForTest = 127

func condenseEnv(t *testing.T) string {
	t.Helper()
	stateDir := t.TempDir()
	t.Setenv(envx.SessionVar, "s1")
	return stateDir
}

func runCondense(t *testing.T, stateDir string, args ...string) (int, string, string) {
	t.Helper()
	var out, errOut strings.Builder
	code := Run(t.Context(), Needs{Messages: clitext.NewMessages(), StateDir: stateDir, Stdout: &out, Stderr: &errOut}, args)
	return code, out.String(), errOut.String()
}

func TestCondenseRefusesWithoutASession(t *testing.T) {
	stateDir := condenseEnv(t)
	t.Setenv(envx.SessionVar, "  ")
	marker := filepath.Join(t.TempDir(), "ran")
	code, out, _ := runCondense(t, stateDir, "--filter", "rg", "--", "touch", marker)
	if code != exitUsage {
		t.Fatalf("exit = %d, want %d", code, exitUsage)
	}
	if out != "" {
		t.Fatalf("stdout = %q, want nothing", out)
	}
	if _, err := os.Stat(marker); err == nil {
		t.Fatal("the command ran without a session")
	}
}

func TestCondenseUsageErrorsRunNothing(t *testing.T) {
	stateDir := condenseEnv(t)
	marker := filepath.Join(t.TempDir(), "ran")
	cases := map[string][]string{
		"no arguments":     nil,
		"no split":         {"--filter", "rg", "touch", marker},
		"no filter":        {"--filter", "", "--", "touch", marker},
		"no command":       {"--filter", "rg", "--"},
		"wrong flag order": {"--", "rg", "--filter", "rg", "touch", marker},
	}
	for name, args := range cases {
		t.Run(name, func(t *testing.T) {
			code, _, _ := runCondense(t, stateDir, args...)
			if code != exitUsage {
				t.Fatalf("exit = %d, want %d", code, exitUsage)
			}
			if _, err := os.Stat(marker); err == nil {
				t.Fatal("the command ran on a usage error")
			}
		})
	}
}

func TestCondenseKeepsTheCompleteOutputAndNamesItsFile(t *testing.T) {
	stateDir := condenseEnv(t)
	t.Setenv("PATH", t.TempDir())
	code, out, _ := runCondense(t, stateDir, "--filter", "rg", "--", "/bin/sh", "-c", "echo kept; echo second; exit 3")
	if code != 3 {
		t.Fatalf("exit = %d, want 3", code)
	}
	dir := filepath.Join(stateDir, "condensed", "s1")
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 1 {
		t.Fatalf("condensed files = %v, err %v", entries, err)
	}
	raw := filepath.Join(dir, entries[0].Name())
	content, err := os.ReadFile(raw)
	if err != nil {
		t.Fatal(err)
	}
	if string(content) != "kept\nsecond\n" {
		t.Fatalf("raw file = %q", content)
	}
	if !strings.Contains(out, "kept\nsecond\n") || !strings.Contains(out, raw) {
		t.Fatalf("stdout = %q, want the output and the path %s", out, raw)
	}
}

func TestCondenseShowsTheRTKFilterAndKeepsTheRawFile(t *testing.T) {
	stateDir := condenseEnv(t)
	bin := t.TempDir()
	fake := "#!/bin/sh\ncat >/dev/null\necho FILTERED\n"
	if err := os.WriteFile(filepath.Join(bin, "rtk"), []byte(fake), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	_, out, _ := runCondense(t, stateDir, "--filter", "rg", "--", "/bin/sh", "-c", "echo raw-line")
	if !strings.Contains(out, "FILTERED") || strings.Contains(out, "raw-line") {
		t.Fatalf("stdout = %q, want only the filtered output and the marker", out)
	}
	entries, err := os.ReadDir(filepath.Join(stateDir, "condensed", "s1"))
	if err != nil || len(entries) != 1 {
		t.Fatalf("condensed files = %v, err %v", entries, err)
	}
	content, err := os.ReadFile(filepath.Join(stateDir, "condensed", "s1", entries[0].Name()))
	if err != nil {
		t.Fatal(err)
	}
	if string(content) != "raw-line\n" {
		t.Fatalf("raw file = %q", content)
	}
}

func TestCondenseReportsAFailedCommandWithItsExitCode(t *testing.T) {
	stateDir := condenseEnv(t)
	t.Setenv("PATH", t.TempDir())
	code, _, errOut := runCondense(t, stateDir, "--filter", "rg", "--", "herrscher-no-such-command-336")
	if code != exitNotStartedForTest {
		t.Fatalf("exit = %d, want %d", code, exitNotStartedForTest)
	}
	if errOut == "" {
		t.Fatal("a command that cannot start printed no error")
	}
}
