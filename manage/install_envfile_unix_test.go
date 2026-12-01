//go:build unix

package manage

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/internal/errwriter"
)

func TestInstallWithAHostForwardsTheEnvFileAsAnAbsolutePath(t *testing.T) {
	tools, host, work := t.TempDir(), t.TempDir(), t.TempDir()
	record := filepath.Join(tools, "service-install.args")
	recorder := filepath.Join(tools, "recorder")
	writeScript(t, recorder, "#!/bin/sh\nprintf '%s\\n' \"$@\" > \"$HERRSCHER_TEST_RECORD\"\n")
	writeScript(t, filepath.Join(tools, "go"), "#!/bin/sh\ncp \"$HERRSCHER_TEST_RECORDER\" herrscher\n")
	if err := os.WriteFile(filepath.Join(host, manifestFile), []byte("package main\n"), modeFile); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", tools+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("HERRSCHER_TEST_RECORD", record)
	t.Setenv("HERRSCHER_TEST_RECORDER", recorder)
	t.Chdir(work)

	errOut := errwriter.New(os.Stderr)
	if code := installHost(t.Context(), clitext.NewMessages(), errOut, errOut, []string{"--host", host, "--", "--env-file", "rel.env"}); code != 0 {
		t.Fatalf("install exited %d", code)
	}
	recorded, err := os.ReadFile(record)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"service", "install", "--env-file", filepath.Join(work, "rel.env")}
	if got := strings.Fields(string(recorded)); !slices.Equal(got, want) {
		t.Fatalf("service install ran with %q, want %q so the env file is the one next to the operator, not in the host module", got, want)
	}
}

func writeScript(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o700); err != nil {
		t.Fatal(err)
	}
}
