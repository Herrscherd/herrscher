package gitenvtest

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

// InstallGitSpy puts a git shim ahead of the real git on PATH for the rest of tb, records the arguments of every call in a log, and returns the log path; it skips tb on Windows, where the shim cannot run.
func InstallGitSpy(tb testing.TB) string {
	tb.Helper()
	if runtime.GOOS == "windows" {
		tb.Skip("the recording git shim is an extensionless POSIX script, which PATHEXT never runs on Windows")
	}
	gitPath, err := exec.LookPath("git")
	if err != nil {
		tb.Fatal(err)
	}
	bin := tb.TempDir()
	logPath := filepath.Join(tb.TempDir(), "git-calls.log")
	if err := os.WriteFile(logPath, nil, 0o600); err != nil {
		tb.Fatal(err)
	}
	script := "#!/bin/sh\necho \"$*\" >> '" + logPath + "'\nexec '" + gitPath + "' \"$@\"\n"
	if err := os.WriteFile(filepath.Join(bin, "git"), []byte(script), 0o700); err != nil {
		tb.Fatal(err)
	}
	tb.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	return logPath
}

// GitCalls returns the calls recorded at logPath by a spy from InstallGitSpy, one line per call.
func GitCalls(tb testing.TB, logPath string) string {
	tb.Helper()
	calls, err := os.ReadFile(logPath)
	if err != nil {
		tb.Fatal(err)
	}
	return string(calls)
}

// RunsPatchDiff reports whether calls include a git diff that prints patch text, meaning a diff run without --numstat or --name-status.
func RunsPatchDiff(tb testing.TB, calls string) bool {
	tb.Helper()
	for _, line := range strings.Split(calls, "\n") {
		fields := strings.Fields(line)
		if slices.Contains(fields, "diff") && !slices.Contains(fields, "--numstat") && !slices.Contains(fields, "--name-status") {
			return true
		}
	}
	return false
}
