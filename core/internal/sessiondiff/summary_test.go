package sessiondiff

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/testsupport/gitspytest"
)

func TestSummarizeCountsLikeDiffWithoutAnyPatch(t *testing.T) {
	dir := newRepo(t)
	runGit(t, dir, "checkout", "-q", "main")
	writeFile(t, filepath.Join(dir, "moved.txt"), "alpha\nbeta\ngamma\ndelta\n")
	writeFile(t, filepath.Join(dir, "gone.txt"), "bye\n")
	runGit(t, dir, "add", "-A")
	runGit(t, dir, "commit", "-q", "-m", "base files")
	runGit(t, dir, "checkout", "-q", "session/x")
	runGit(t, dir, "merge", "-q", "--ff-only", "main")
	writeFile(t, filepath.Join(dir, "a.txt"), "one\nthree\n")
	writeFile(t, filepath.Join(dir, "b.txt"), "fresh\n")
	runGit(t, dir, "add", "-A")
	runGit(t, dir, "commit", "-q", "-m", "work")
	writeFile(t, filepath.Join(dir, "b.txt"), "fresh\nmore\n")
	runGit(t, dir, "mv", "moved.txt", "renamed.txt")
	runGit(t, dir, "rm", "-q", "gone.txt")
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

	if len(full.Files) != 6 {
		t.Fatalf("fixture changed %d files, want 6: %+v", len(full.Files), full.Files)
	}
	if summary.Totals != full.Totals || summary.Base != full.Base || summary.Head != full.Head {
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
	if got := summaryStatus(t, summary, "renamed.txt"); got != "renamed" {
		t.Fatalf("renamed.txt status = %q, want renamed", got)
	}
	if got := summaryStatus(t, summary, "gone.txt"); got != "deleted" {
		t.Fatalf("gone.txt status = %q, want deleted", got)
	}
}

func summaryStatus(t *testing.T, summary Summary, path string) string {
	t.Helper()
	for _, file := range summary.Files {
		if file.Path == path {
			return string(file.Status)
		}
	}
	t.Fatalf("%s is not listed in %+v", path, summary.Files)
	return ""
}

func TestSummarizeSpawnsNoPatchOrFingerprintCommand(t *testing.T) {
	dir := newRepo(t)
	writeFile(t, filepath.Join(dir, "a.txt"), "changed\n")
	writeFile(t, filepath.Join(dir, "new.txt"), "new\n")
	logPath := gitspytest.InstallGitSpy(t)

	if _, err := Diff(t.Context(), dir, "", DefaultLimits()); err != nil {
		t.Fatal(err)
	}
	if calls := gitspytest.GitCalls(t, logPath); !gitspytest.RunsPatchDiff(t, calls) {
		t.Fatalf("control: Diff ran no patch diff, so the git spy is blind to patches:\n%s", calls)
	}
	if err := os.WriteFile(logPath, nil, 0o600); err != nil {
		t.Fatal(err)
	}

	if _, err := Summarize(t.Context(), dir, ""); err != nil {
		t.Fatal(err)
	}
	if calls := gitspytest.GitCalls(t, logPath); gitspytest.RunsPatchDiff(t, calls) || strings.Contains(calls, "hash-object") {
		t.Fatalf("Summarize spawned a patch or fingerprint command:\n%s", calls)
	}
}
