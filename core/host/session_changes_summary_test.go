package host

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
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
	Files     []changedFile `json:"files"`
	Totals    changedTotals `json:"totals"`
	Truncated bool          `json:"truncated"`
}

func changesFixtureWithUntracked(t *testing.T) string {
	t.Helper()
	dir := changesFixtureRepo(t)
	if err := os.WriteFile(filepath.Join(dir, "notes.txt"), []byte("one\ntwo\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return dir
}

func decodeChanges(t *testing.T, out string) changesList {
	t.Helper()
	var list changesList
	if err := json.Unmarshal([]byte(out), &list); err != nil {
		t.Fatalf("output is not JSON: %v\n%s", err, out)
	}
	return list
}

func TestSessionChangesSummaryTotalsMatchTheFullDiff(t *testing.T) {
	reg := changesRegistry(t, prState(t, changesFixtureWithUntracked(t), ""))

	fullOut, err := runChanges(t, reg, "--name=alpha", "--json")
	if err != nil {
		t.Fatal(err)
	}
	summaryOut, err := runChanges(t, reg, "--name=alpha", "--json", "--summary")
	if err != nil {
		t.Fatal(err)
	}
	full, summary := decodeChanges(t, fullOut), decodeChanges(t, summaryOut)

	if len(summary.Files) != 2 {
		t.Fatalf("summary files = %+v, want frame.go and notes.txt", summary.Files)
	}
	if summary.Totals != full.Totals || summary.Truncated != full.Truncated {
		t.Fatalf("summary totals = %+v truncated %v, full totals = %+v truncated %v", summary.Totals, summary.Truncated, full.Totals, full.Truncated)
	}
	if !slices.Equal(summary.Files, full.Files) {
		t.Fatalf("summary files = %+v, full files = %+v", summary.Files, full.Files)
	}
}

func TestSessionChangesSummaryHasNoPatchFieldAndTheFullOneDoes(t *testing.T) {
	reg := changesRegistry(t, prState(t, changesFixtureWithUntracked(t), ""))

	fullOut, err := runChanges(t, reg, "--name=alpha", "--json")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(fullOut, `"patch"`) {
		t.Fatalf("control: the full output carries no patch field:\n%s", fullOut)
	}
	summaryOut, err := runChanges(t, reg, "--name=alpha", "--json", "--summary")
	if err != nil {
		t.Fatal(err)
	}

	var top map[string]json.RawMessage
	if err := json.Unmarshal([]byte(summaryOut), &top); err != nil {
		t.Fatalf("output is not JSON: %v\n%s", err, summaryOut)
	}
	if got := sortedKeys(top); !slices.Equal(got, []string{"base", "baseSource", "files", "head", "session", "totals", "truncated"}) {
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
	reg := changesRegistry(t, prState(t, changesFixtureWithUntracked(t), ""))
	calls := spyGitCalls(t)

	if _, err := runChanges(t, reg, "--name=alpha", "--json"); err != nil {
		t.Fatal(err)
	}
	if !runsPatchDiff(readFileOrFail(t, calls)) {
		t.Fatalf("control: the full diff ran no patch diff, so the git spy is blind to patches:\n%s", readFileOrFail(t, calls))
	}
	if err := os.WriteFile(calls, nil, 0o600); err != nil {
		t.Fatal(err)
	}

	if _, err := runChanges(t, reg, "--name=alpha", "--json", "--summary"); err != nil {
		t.Fatal(err)
	}
	if got := readFileOrFail(t, calls); runsPatchDiff(got) || strings.Contains(got, "hash-object") {
		t.Fatalf("summary spawned a patch or fingerprint command:\n%s", got)
	}
}

func spyGitCalls(t *testing.T) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the recording git shim is an extensionless POSIX script, which PATHEXT never runs on Windows")
	}
	realGit, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	bin := t.TempDir()
	calls := filepath.Join(t.TempDir(), "calls.log")
	script := "#!/bin/sh\necho \"$*\" >> '" + calls + "'\nexec '" + realGit + "' \"$@\"\n"
	if err := os.WriteFile(filepath.Join(bin, "git"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	return calls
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

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for key := range m {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	return keys
}
