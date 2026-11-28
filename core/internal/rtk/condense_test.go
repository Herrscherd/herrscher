package rtk

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func fakeCommand(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "tool")
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+body+"\n"), 0o755); err != nil {
		t.Fatalf("write fake command: %v", err)
	}
	return path
}

func marker(path string) string {
	return "[full output: " + path + "]"
}

func rawFiles(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read %s: %v", dir, err)
	}
	var names []string
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	return names
}

func runJob(t *testing.T, job Job) (int, string, error) {
	t.Helper()
	var out bytes.Buffer
	job.Stdout = &out
	job.Marker = marker
	if job.Keep == 0 {
		job.Keep = 50
	}
	code, err := Run(context.Background(), job)
	return code, out.String(), err
}

func TestRunKeepsTheRawOutputByteForByte(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "condensed")
	argv := []string{"sh", "-c", "printf 'a\\nb\\n'; printf 'err\\n' >&2; exit 3"}
	code, out, err := runJob(t, Job{Dir: dir, Argv: argv})
	if err != nil || code != 3 {
		t.Fatalf("Run = %d, %v; want 3, nil", code, err)
	}
	files := rawFiles(t, dir)
	if len(files) != 1 {
		t.Fatalf("kept files = %v, want one", files)
	}
	raw, err := os.ReadFile(filepath.Join(dir, files[0]))
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != "a\nb\nerr\n" {
		t.Fatalf("raw file = %q, want the command output byte for byte", raw)
	}
	if !strings.Contains(out, marker(filepath.Join(dir, files[0]))) {
		t.Fatalf("condensed output %q does not name the kept file", out)
	}
}

func TestRunKeepsTheFileOwnerOnlyAndItsDirectoryPrivate(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "condensed")
	if _, _, err := runJob(t, Job{Dir: dir, Argv: []string{"true"}}); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(dir)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o700 {
		t.Fatalf("directory mode %o, want 0700", info.Mode().Perm())
	}
	for _, name := range rawFiles(t, dir) {
		file, err := os.Stat(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		if file.Mode().Perm() != 0o600 {
			t.Fatalf("kept file mode %o, want 0600", file.Mode().Perm())
		}
	}
}

func TestRunPrintsTheFilteredOutputAndThenThePath(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "condensed")
	rtk := fakeRTK(t, `cat >/dev/null; echo filtered`)
	_, out, err := runJob(t, Job{Dir: dir, Binary: rtk, Filter: "rg", Argv: []string{"sh", "-c", "echo raw"}})
	if err != nil {
		t.Fatal(err)
	}
	kept := filepath.Join(dir, rawFiles(t, dir)[0])
	if out != "filtered\n"+marker(kept)+"\n" {
		t.Fatalf("condensed output = %q", out)
	}
}

func TestRunShowsTheCompleteOutputWhenRTKFails(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "condensed")
	rtk := fakeRTK(t, `cat >/dev/null; exit 1`)
	_, out, err := runJob(t, Job{Dir: dir, Binary: rtk, Filter: "rg", Argv: []string{"sh", "-c", "echo raw; echo more"}})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(out, "raw\nmore\n") {
		t.Fatalf("a failing rtk hid the output: %q", out)
	}
}

func TestRunShowsTheCompleteOutputWhenRTKIsAbsent(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "condensed")
	_, out, err := runJob(t, Job{Dir: dir, Argv: []string{"sh", "-c", "echo raw"}})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(out, "raw\n") {
		t.Fatalf("an absent rtk hid the output: %q", out)
	}
}

func TestRunShowsTheCompleteOutputWhenRTKAnswersTooLate(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "condensed")
	rtk := fakeRTK(t, `cat >/dev/null; sleep 30`)
	started := time.Now()
	_, out, err := runJob(t, Job{Dir: dir, Binary: rtk, Filter: "rg", Argv: []string{"sh", "-c", "echo raw"}})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(out, "raw\n") || time.Since(started) > 2*pipeWait+2*time.Second {
		t.Fatalf("slow rtk: output %q after %s", out, time.Since(started))
	}
}

func TestRunAddsTheMissingNewlineBeforeThePath(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "condensed")
	_, out, err := runJob(t, Job{Dir: dir, Argv: []string{"printf", "no newline"}})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(out, "no newline\n[full output: ") {
		t.Fatalf("output %q", out)
	}
}

func TestRunReturnsTheExitCodeOfTheCommand(t *testing.T) {
	code, _, err := runJob(t, Job{Dir: filepath.Join(t.TempDir(), "c"), Argv: []string{"sh", "-c", "exit 7"}})
	if err != nil || code != 7 {
		t.Fatalf("Run = %d, %v; want 7, nil", code, err)
	}
}

func TestRunDoesNotRunAMissingCommand(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "condensed")
	code, out, err := runJob(t, Job{Dir: dir, Argv: []string{filepath.Join(t.TempDir(), "absent")}})
	if err == nil || code != exitNotStarted {
		t.Fatalf("Run = %d, %v; want a start failure", code, err)
	}
	if out != "" || len(rawFiles(t, dir)) != 0 {
		t.Fatalf("a command that did not start left output %q or files %v", out, rawFiles(t, dir))
	}
}

func TestRunExecutesTheCommandOnce(t *testing.T) {
	counter := filepath.Join(t.TempDir(), "calls")
	tool := fakeCommand(t, `echo run >> `+counter)
	if _, _, err := runJob(t, Job{Dir: filepath.Join(t.TempDir(), "c"), Argv: []string{tool}}); err != nil {
		t.Fatal(err)
	}
	calls, err := os.ReadFile(counter)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(string(calls), "run") != 1 {
		t.Fatalf("the command ran %q, want once", calls)
	}
}

func TestRunKeepsOnlyTheNewestOutputsOfTheSession(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "condensed")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	old := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	for _, name := range []string{"out-a.raw", "out-b.raw", "out-c.raw"} {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte("old"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(path, old, old); err != nil {
			t.Fatal(err)
		}
	}
	if _, _, err := runJob(t, Job{Dir: dir, Keep: 2, Argv: []string{"true"}}); err != nil {
		t.Fatal(err)
	}
	if got := rawFiles(t, dir); len(got) != 2 {
		t.Fatalf("kept %v, want the two newest", got)
	}
}

func TestRemoveCondensedDeletesTheSessionDirectoryOnly(t *testing.T) {
	part := t.TempDir()
	mine := CondensedDir(part, "alpha")
	other := CondensedDir(part, "beta")
	for _, dir := range []string{mine, other} {
		if _, _, err := runJob(t, Job{Dir: dir, Argv: []string{"true"}}); err != nil {
			t.Fatal(err)
		}
	}
	if err := RemoveCondensed(part, "alpha"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(mine); !os.IsNotExist(err) {
		t.Fatalf("the session directory survived: %v", err)
	}
	if _, err := os.Stat(other); err != nil {
		t.Fatalf("another session's directory was removed: %v", err)
	}
}

func TestCondensedDirIsUnderTheStateDirectory(t *testing.T) {
	part := t.TempDir()
	dir := CondensedDir(part, "alpha")
	if filepath.Dir(dir) != filepath.Join(part, "condensed") {
		t.Fatalf("CondensedDir = %q, want a child of %s/condensed", dir, part)
	}
}
