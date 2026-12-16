// Package gitspytest records the git calls made by the code under test through a shim placed ahead of the real git.
package gitspytest

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

const (
	logFileMode    = 0o600
	shimScriptMode = 0o700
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
	if err := os.WriteFile(logPath, nil, logFileMode); err != nil {
		tb.Fatal(err)
	}
	script := "#!/bin/sh\necho \"$*\" >> '" + logPath + "'\nexec '" + gitPath + "' \"$@\"\n"
	shimPath := filepath.Join(bin, "git")
	if err := os.WriteFile(shimPath, []byte(script), logFileMode); err != nil {
		tb.Fatal(err)
	}
	if err := os.Chmod(shimPath, shimScriptMode); err != nil {
		tb.Fatal(err)
	}
	tb.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	return logPath
}

// GitCalls returns the calls recorded at logPath by a spy from InstallGitSpy, one line per call.
func GitCalls(tb testing.TB, logPath string) string {
	tb.Helper()
	calls, err := os.ReadFile(filepath.Clean(logPath))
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
