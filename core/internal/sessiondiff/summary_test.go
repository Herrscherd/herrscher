package sessiondiff

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

func TestSummarizeCountsLikeDiffWithoutAnyPatch(t *testing.T) {
	dir := newRepo(t)
	writeFile(t, filepath.Join(dir, "a.txt"), "one\nthree\n")
	writeFile(t, filepath.Join(dir, "b.txt"), "fresh\n")
	runGit(t, dir, "add", "-A")
	runGit(t, dir, "commit", "-q", "-m", "work")
	writeFile(t, filepath.Join(dir, "b.txt"), "fresh\nmore\n")
	writeFile(t, filepath.Join(dir, "c.txt"), "untracked\n")
	writeFile(t, filepath.Join(dir, "huge.txt"), strings.Repeat("x", defaultFilePatchBytes+1))

	full, err := Diff(t.Context(), dir, "", DefaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	summary, err := Summarize(t.Context(), dir, "")
	if err != nil {
		t.Fatal(err)
	}

	if len(full.Files) != 4 {
		t.Fatalf("fixture changed %d files, want 4: %+v", len(full.Files), full.Files)
	}
	if summary.Totals != full.Totals || summary.Truncated != full.Truncated || summary.Base != full.Base || summary.Head != full.Head {
		t.Fatalf("summary = %+v, full = %+v", summary, full)
	}
	if len(summary.Files) != len(full.Files) {
		t.Fatalf("summary lists %d files, full lists %d", len(summary.Files), len(full.Files))
	}
	for idx, file := range summary.Files {
		want := full.Files[idx]
		if file.Path != want.Path || file.Status != want.Status || file.Added != want.Added || file.Removed != want.Removed {
			t.Fatalf("summary file %d = %+v, full = %+v", idx, file, want)
		}
	}
}

func TestSummarizeSpawnsNoPatchOrFingerprintCommand(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the git spy is a POSIX shell script")
	}
	dir := newRepo(t)
	writeFile(t, filepath.Join(dir, "a.txt"), "changed\n")
	writeFile(t, filepath.Join(dir, "new.txt"), "new\n")
	logPath := installGitSpy(t)

	if _, err := Diff(t.Context(), dir, "", DefaultLimits()); err != nil {
		t.Fatal(err)
	}
	if calls := readSpy(t, logPath); !runsPatchDiff(calls) {
		t.Fatalf("control: Diff ran no patch diff, so the git spy is blind to patches:\n%s", calls)
	}
	if err := os.WriteFile(logPath, nil, 0o600); err != nil {
		t.Fatal(err)
	}

	if _, err := Summarize(t.Context(), dir, ""); err != nil {
		t.Fatal(err)
	}
	if calls := readSpy(t, logPath); runsPatchDiff(calls) || strings.Contains(calls, "hash-object") {
		t.Fatalf("Summarize spawned a patch or fingerprint command:\n%s", calls)
	}
}

func readSpy(t *testing.T, logPath string) string {
	t.Helper()
	calls, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatal(err)
	}
	return string(calls)
}

func runsPatchDiff(calls string) bool {
	for _, line := range strings.Split(calls, "\n") {
		fields := strings.Fields(line)
		if slices.Contains(fields, "diff") && !slices.Contains(fields, "--numstat") && !slices.Contains(fields, "--name-status") {
			return true
		}
	}
	return false
}
