package rtk

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

const testSession = "alpha"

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

func sessionDir(state string) string {
	return CondensedDir(state, testSession)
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

type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) {
	return 0, errors.New("stdout closed")
}

func runJob(t *testing.T, job Job) (int, string, error) {
	t.Helper()
	if job.StateDir == "" {
		job.StateDir = t.TempDir()
	}
	if job.Session == "" {
		job.Session = testSession
	}
	var out bytes.Buffer
	if job.Stdout == nil {
		job.Stdout = &out
	}
	job.Marker = marker
	job.Skipped = func(limit int64) string { return "skipped above " + strconv.FormatInt(limit, 10) }
	if job.Keep == 0 {
		job.Keep = 50
	}
	code, err := Run(context.Background(), job)
	return code, out.String(), err
}

func TestRunKeepsTheRawOutputByteForByte(t *testing.T) {
	state := t.TempDir()
	argv := []string{"sh", "-c", "printf 'a\\nb\\n'; printf 'err\\n' >&2; exit 3"}
	code, out, err := runJob(t, Job{StateDir: state, Argv: argv})
	if err != nil || code != 3 {
		t.Fatalf("Run = %d, %v; want 3, nil", code, err)
	}
	dir := sessionDir(state)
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
	state := t.TempDir()
	if _, _, err := runJob(t, Job{StateDir: state, Argv: []string{"true"}}); err != nil {
		t.Fatal(err)
	}
	dir := sessionDir(state)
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
	state := t.TempDir()
	rtk := fakeRTK(t, `cat >/dev/null; echo filtered`)
	_, out, err := runJob(t, Job{StateDir: state, Binary: rtk, Filter: "rg", Argv: []string{"sh", "-c", "echo raw"}})
	if err != nil {
		t.Fatal(err)
	}
	kept := filepath.Join(sessionDir(state), rawFiles(t, sessionDir(state))[0])
	if out != "filtered\n"+marker(kept)+"\n" {
		t.Fatalf("condensed output = %q", out)
	}
}

func TestRunShowsAFailedCommandAsWrittenNotThroughTheFilter(t *testing.T) {
	state := t.TempDir()
	rtk := fakeRTK(t, `cat >/dev/null; echo filtered`)
	code, out, err := runJob(t, Job{StateDir: state, Binary: rtk, Filter: "git-status", Argv: []string{"sh", "-c", "echo 'fatal: not a git repository'; exit 128"}})
	if err != nil || code != 128 {
		t.Fatalf("Run = %d, %v; want 128, nil", code, err)
	}
	kept := filepath.Join(sessionDir(state), rawFiles(t, sessionDir(state))[0])
	if out != "fatal: not a git repository\n"+marker(kept)+"\n" {
		t.Fatalf("condensed output = %q, want the failed command's output as written", out)
	}
}

func TestRunShowsTheCompleteOutputWhenRTKFails(t *testing.T) {
	rtk := fakeRTK(t, `cat >/dev/null; exit 1`)
	_, out, err := runJob(t, Job{Binary: rtk, Filter: "rg", Argv: []string{"sh", "-c", "echo raw; echo more"}})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(out, "raw\nmore\n") {
		t.Fatalf("a failing rtk hid the output: %q", out)
	}
}

func TestRunShowsTheCompleteOutputWhenRTKIsAbsent(t *testing.T) {
	_, out, err := runJob(t, Job{Argv: []string{"sh", "-c", "echo raw"}})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(out, "raw\n") {
		t.Fatalf("an absent rtk hid the output: %q", out)
	}
}

func TestRunShowsTheCompleteOutputWhenRTKAnswersTooLate(t *testing.T) {
	rtk := fakeRTK(t, `cat >/dev/null; sleep 30`)
	started := time.Now()
	_, out, err := runJob(t, Job{Binary: rtk, Filter: "rg", Argv: []string{"sh", "-c", "echo raw"}})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(out, "raw\n") || time.Since(started) > 2*pipeWait+2*time.Second {
		t.Fatalf("slow rtk: output %q after %s", out, time.Since(started))
	}
}

func TestRunAddsTheMissingNewlineBeforeThePath(t *testing.T) {
	_, out, err := runJob(t, Job{Argv: []string{"printf", "no newline"}})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(out, "no newline\n[full output: ") {
		t.Fatalf("output %q", out)
	}
}

func TestRunReturnsTheExitCodeOfTheCommand(t *testing.T) {
	code, _, err := runJob(t, Job{Argv: []string{"sh", "-c", "exit 7"}})
	if err != nil || code != 7 {
		t.Fatalf("Run = %d, %v; want 7, nil", code, err)
	}
}

func TestRunKeepsTheExitCodeWhenTheOutputCannotBeShown(t *testing.T) {
	state := t.TempDir()
	code, _, err := runJob(t, Job{StateDir: state, Stdout: failingWriter{}, Argv: []string{"sh", "-c", "echo raw; exit 4"}})
	if err == nil || code != 4 {
		t.Fatalf("Run = %d, %v; want the command's code 4 with an error", code, err)
	}
	if len(rawFiles(t, sessionDir(state))) != 1 {
		t.Fatalf("the complete output was not kept when it could not be shown")
	}
}

func TestRunDoesNotRunAMissingCommand(t *testing.T) {
	state := t.TempDir()
	code, out, err := runJob(t, Job{StateDir: state, Argv: []string{filepath.Join(t.TempDir(), "absent")}})
	if err == nil || code != exitNotStarted {
		t.Fatalf("Run = %d, %v; want a start failure", code, err)
	}
	if out != "" || len(rawFiles(t, sessionDir(state))) != 0 {
		t.Fatalf("a command that did not start left output %q or files %v", out, rawFiles(t, sessionDir(state)))
	}
}

func TestRunExecutesTheCommandOnce(t *testing.T) {
	counter := filepath.Join(t.TempDir(), "calls")
	tool := fakeCommand(t, `echo run >> `+counter)
	if _, _, err := runJob(t, Job{Argv: []string{tool}}); err != nil {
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
	state := t.TempDir()
	dir := sessionDir(state)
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
	if _, _, err := runJob(t, Job{StateDir: state, Keep: 2, Argv: []string{"true"}}); err != nil {
		t.Fatal(err)
	}
	if got := rawFiles(t, dir); len(got) != 2 {
		t.Fatalf("kept %v, want the two newest", got)
	}
}

func TestRemoveCondensedDeletesTheSessionDirectoryOnly(t *testing.T) {
	part := t.TempDir()
	for _, session := range []string{"alpha", "beta"} {
		if _, _, err := runJob(t, Job{StateDir: part, Session: session, Argv: []string{"true"}}); err != nil {
			t.Fatal(err)
		}
	}
	mine := CondensedDir(part, "alpha")
	other := CondensedDir(part, "beta")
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

func recordingRTK(t *testing.T) (string, string) {
	t.Helper()
	record := filepath.Join(t.TempDir(), "record")
	body := `printf '%s\n' "$@" > ` + record + `.argv; cat > ` + record + `.stdin; echo filtered`
	return fakeCommand(t, body), record
}

func TestRunGivesRTKTheRawOutputAndNeverTheAgentArgv(t *testing.T) {
	rtk, record := recordingRTK(t)
	_, _, err := runJob(t, Job{Binary: rtk, Filter: "rg", Argv: []string{"sh", "-c", "printf 'raw one\\nraw two\\n'"}})
	if err != nil {
		t.Fatal(err)
	}
	stdin, err := os.ReadFile(record + ".stdin")
	if err != nil {
		t.Fatal(err)
	}
	if string(stdin) != "raw one\nraw two\n" {
		t.Fatalf("rtk stdin = %q, want the raw output", stdin)
	}
	argv, err := os.ReadFile(record + ".argv")
	if err != nil {
		t.Fatal(err)
	}
	if string(argv) != "pipe\n-f\nrg\n" {
		t.Fatalf("rtk argv = %q, want pipe -f rg only", argv)
	}
}

func TestRunPassesOutputAboveTheLimitThroughWithoutRTK(t *testing.T) {
	rtk, record := recordingRTK(t)
	state := t.TempDir()
	job := Job{StateDir: state, Binary: rtk, Filter: "rg", inputLimit: 16, Argv: []string{"sh", "-c", "printf '0123456789abcdefghij\\n'"}}
	_, out, err := runJob(t, job)
	if err != nil {
		t.Fatal(err)
	}
	kept := filepath.Join(sessionDir(state), rawFiles(t, sessionDir(state))[0])
	if want := "0123456789abcdefghij\nskipped above 16\n" + marker(kept) + "\n"; out != want {
		t.Fatalf("output = %q, want %q", out, want)
	}
	if _, err := os.Stat(record + ".argv"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("rtk ran on an output above the limit: %v", err)
	}
}

func TestRunStillCondensesOutputAtTheLimit(t *testing.T) {
	rtk, _ := recordingRTK(t)
	job := Job{Binary: rtk, Filter: "rg", inputLimit: 21, Argv: []string{"sh", "-c", "printf '0123456789abcdefghij\\n'"}}
	_, out, err := runJob(t, job)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(out, "filtered\n") {
		t.Fatalf("output at the limit was not condensed: %q", out)
	}
}

func TestRunTightensAnExistingDirectoryToOwnerOnly(t *testing.T) {
	state := t.TempDir()
	dir := sessionDir(state)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, _, err := runJob(t, Job{StateDir: state, Argv: []string{"true"}}); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(dir)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o700 {
		t.Fatalf("directory mode %o, want 0700", info.Mode().Perm())
	}
}

func TestRunRefusesASessionDirectorySymlinkAndLeavesItsTargetAlone(t *testing.T) {
	state := t.TempDir()
	target := t.TempDir()
	if err := os.Chmod(target, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(state, condenseDir), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, sessionDir(state)); err != nil {
		t.Fatal(err)
	}
	code, out, err := runJob(t, Job{StateDir: state, Argv: []string{"sh", "-c", "echo raw"}})
	if !errors.Is(err, errNotADirectory) || code != exitUnstorable {
		t.Fatalf("Run = %d, %v; want a refused directory", code, err)
	}
	if out != "" {
		t.Fatalf("a refused directory printed %q", out)
	}
	info, err := os.Stat(target)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o755 || len(rawFiles(t, target)) != 0 {
		t.Fatalf("the symlink target was changed: mode %o, files %v", info.Mode().Perm(), rawFiles(t, target))
	}
}

func TestRunRefusesASymlinkedParentAndLeavesItsTargetAlone(t *testing.T) {
	state := t.TempDir()
	target := t.TempDir()
	if err := os.Symlink(target, filepath.Join(state, condenseDir)); err != nil {
		t.Fatal(err)
	}
	code, out, err := runJob(t, Job{StateDir: state, Argv: []string{"sh", "-c", "echo raw"}})
	if !errors.Is(err, errNotADirectory) || code != exitUnstorable {
		t.Fatalf("Run = %d, %v; want a refused parent", code, err)
	}
	if out != "" || len(rawFiles(t, target)) != 0 {
		t.Fatalf("a refused parent printed %q or wrote into its target: %v", out, rawFiles(t, target))
	}
}
