package gitcmd

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/gitenv/gitenvtest"
	"github.com/Herrscherd/herrscher/core/internal/sessionforge/sessionforgetest"
	"github.com/Herrscherd/herrscher/core/internal/sessiongit"
	"github.com/Herrscherd/herrscher/core/internal/testsupport/gitspytest"
)

type changedFile struct {
	Path    string `json:"path"`
	Status  string `json:"status"`
	Added   int    `json:"added"`
	Removed int    `json:"removed"`
}

type changedTotals struct {
	Files   int `json:"files"`
	Added   int `json:"added"`
	Removed int `json:"removed"`
}

type changesList struct {
	Files  []changedFile `json:"files"`
	Totals changedTotals `json:"totals"`
}

func changesFixtureMixed(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "work")
	gitenvtest.Git(t, t.TempDir(), "init", "-q", "-b", "main", dir)
	sessionforgetest.Commit(t, dir, "v1\n")
	writeNamed(t, dir, "moved.txt", "alpha\nbeta\ngamma\ndelta\n")
	writeNamed(t, dir, "gone.txt", "bye\n")
	gitenvtest.Git(t, dir, "add", "-A")
	gitenvtest.Git(t, dir, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "-m", "base files")
	gitenvtest.Git(t, dir, "checkout", "-q", "-b", "feat")
	sessionforgetest.Commit(t, dir, "v2\n")
	gitenvtest.Git(t, dir, "mv", "moved.txt", "renamed.txt")
	gitenvtest.Git(t, dir, "rm", "-q", "gone.txt")
	sessionforgetest.Write(t, dir, "v3\n")
	writeNamed(t, dir, "notes.txt", "one\ntwo\n")
	return dir
}

func writeNamed(t *testing.T, dir, name, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func decodeChanges(t *testing.T, out string) changesList {
	t.Helper()
	var list changesList
	if err := json.Unmarshal([]byte(out), &list); err != nil {
		t.Fatalf("output is not JSON: %v\n%s", err, out)
	}
	return list
}

func changedStatus(t *testing.T, files []changedFile, path string) string {
	t.Helper()
	for _, file := range files {
		if file.Path == path {
			return file.Status
		}
	}
	t.Fatalf("%s is not listed in %+v", path, files)
	return ""
}

func TestSessionChangesSummaryTotalsMatchTheFullDiff(t *testing.T) {
	st := alpha(sessiongit.Session{Dir: changesFixtureMixed(t)})

	fullOut, err := runChanges(t, st, "--name=alpha", "--json")
	if err != nil {
		t.Fatal(err)
	}
	summaryOut, err := runChanges(t, st, "--name=alpha", "--json", "--summary")
	if err != nil {
		t.Fatal(err)
	}
	full, summary := decodeChanges(t, fullOut), decodeChanges(t, summaryOut)

	if len(summary.Files) != 4 {
		t.Fatalf("summary files = %+v, want frame.go, renamed.txt, gone.txt and notes.txt", summary.Files)
	}
	if summary.Totals != full.Totals {
		t.Fatalf("summary totals = %+v, full totals = %+v", summary.Totals, full.Totals)
	}
	if !slices.Equal(summary.Files, full.Files) {
		t.Fatalf("summary files = %+v, full files = %+v", summary.Files, full.Files)
	}
	if got := changedStatus(t, summary.Files, "renamed.txt"); got != "renamed" {
		t.Fatalf("renamed.txt status = %q, want renamed", got)
	}
	if got := changedStatus(t, summary.Files, "gone.txt"); got != "deleted" {
		t.Fatalf("gone.txt status = %q, want deleted", got)
	}
}

func TestSessionChangesSummaryHasNoPatchFieldAndTheFullOneDoes(t *testing.T) {
	st := alpha(sessiongit.Session{Dir: changesFixtureMixed(t)})

	fullOut, err := runChanges(t, st, "--name=alpha", "--json")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(fullOut, `"patch"`) {
		t.Fatalf("control: the full output carries no patch field:\n%s", fullOut)
	}
	summaryOut, err := runChanges(t, st, "--name=alpha", "--json", "--summary")
	if err != nil {
		t.Fatal(err)
	}

	var top map[string]json.RawMessage
	if err := json.Unmarshal([]byte(summaryOut), &top); err != nil {
		t.Fatalf("output is not JSON: %v\n%s", err, summaryOut)
	}
	if got := sortedKeys(top); !slices.Equal(got, []string{"base", "baseSource", "files", "head", "session", "totals"}) {
		t.Fatalf("summary keys = %v", got)
	}
	var files []map[string]json.RawMessage
	if err := json.Unmarshal(top["files"], &files); err != nil {
		t.Fatal(err)
	}
	for _, file := range files {
		if got := sortedKeys(file); !slices.Equal(got, []string{"added", "path", "removed", "status"}) {
			t.Fatalf("summary file keys = %v", got)
		}
	}
}

func TestSessionChangesSummaryRunsNoPatchDiff(t *testing.T) {
	st := alpha(sessiongit.Session{Dir: changesFixtureMixed(t)})
	logPath := gitspytest.InstallGitSpy(t)

	if _, err := runChanges(t, st, "--name=alpha", "--json"); err != nil {
		t.Fatal(err)
	}
	if calls := gitspytest.GitCalls(t, logPath); !gitspytest.RunsPatchDiff(t, calls) {
		t.Fatalf("control: the full diff ran no patch diff, so the git spy is blind to patches:\n%s", calls)
	}
	if err := os.WriteFile(logPath, nil, 0o600); err != nil {
		t.Fatal(err)
	}

	if _, err := runChanges(t, st, "--name=alpha", "--json", "--summary"); err != nil {
		t.Fatal(err)
	}
	if calls := gitspytest.GitCalls(t, logPath); gitspytest.RunsPatchDiff(t, calls) || strings.Contains(calls, "hash-object") {
		t.Fatalf("summary spawned a patch or fingerprint command:\n%s", calls)
	}
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for key := range m {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	return keys
}
