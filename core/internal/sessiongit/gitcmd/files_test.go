package gitcmd

import (
	"encoding/json"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/sessiondiff"
	"github.com/Herrscherd/herrscher/core/internal/sessiongit"
	"github.com/Herrscherd/herrscher/core/internal/sessiongit/sessiongittest"
)

func runFiles(t *testing.T, st recorded, args ...string) (string, error) {
	t.Helper()
	return dispatched(t, st, append([]string{"files"}, args...)...)
}

func filesOf(t *testing.T, out string) []string {
	t.Helper()
	var view struct {
		Files     []string `json:"files"`
		Truncated bool     `json:"truncated"`
	}
	if err := json.Unmarshal([]byte(out), &view); err != nil {
		t.Fatalf("output is not JSON: %v\n%s", err, out)
	}
	return view.Files
}

func TestSessionFilesListsTheWorktreeAsJSON(t *testing.T) {
	dir := sessiongittest.Edited(t)
	sessiongittest.WriteFile(t, filepath.Join(dir, "notes.md"), "n\n")
	st := alpha(sessiongit.Session{Dir: dir})

	out, err := runFiles(t, st, "--name=alpha", "--json")
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"frame.go", "notes.md"}; !slices.Equal(filesOf(t, out), want) {
		t.Fatalf("files = %q, want %q\n%s", filesOf(t, out), want, out)
	}
	var keys map[string]json.RawMessage
	if err := json.Unmarshal([]byte(out), &keys); err != nil {
		t.Fatal(err)
	}
	if len(keys) != 2 || keys["files"] == nil || keys["truncated"] == nil {
		t.Fatalf("keys = %v, want exactly files and truncated", keys)
	}
}

func TestSessionFilesQueryAndLimitReachTheReader(t *testing.T) {
	dir := sessiongittest.Edited(t)
	sessiongittest.WriteFile(t, filepath.Join(dir, "xframe.go"), "e\n")
	st := alpha(sessiongit.Session{Dir: dir})

	out, err := runFiles(t, st, "--name=alpha", "--query=XFRAME", "--limit=5", "--json")
	if err != nil {
		t.Fatal(err)
	}
	if got := filesOf(t, out); !slices.Equal(got, []string{"xframe.go"}) {
		t.Fatalf("files = %q, want only the query match", got)
	}
}

func TestSessionFilesTextPrintsOneEscapedPathPerLine(t *testing.T) {
	dir := sessiongittest.Edited(t)
	sessiongittest.WriteFile(t, dir+"/tab\there.txt", "t\n")
	st := alpha(sessiongit.Session{Dir: dir})

	out, err := runFiles(t, st, "--name=alpha")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, `tab\there.txt`) || strings.ContainsRune(out, '\t') {
		t.Fatalf("text output = %q, want the tab escaped", out)
	}
	if lines := strings.Split(strings.TrimSpace(out), "\n"); len(lines) != 2 {
		t.Fatalf("lines = %q, want one per path", lines)
	}
}

func TestSessionFilesRefusesRemoteSession(t *testing.T) {
	dir := sessiongittest.Edited(t)
	st := alpha(sessiongit.Session{Dir: dir})
	st["remote"] = sessiongit.Session{Name: "remote", Dir: dir, Remote: true}

	_, err := runFiles(t, st, "--name=remote", "--json")
	if err == nil || !strings.Contains(err.Error(), "another machine") {
		t.Fatalf("err = %v, want refusal for a remote session", err)
	}
}

func TestSessionFilesLimitIsDefaultedAndCapped(t *testing.T) {
	dir := sessiongittest.Edited(t)
	for i := range mostFiles + 1 {
		sessiongittest.WriteFile(t, filepath.Join(dir, "listed-"+strconv.Itoa(i)+".txt"), "")
	}
	st := alpha(sessiongit.Session{Dir: dir})
	for _, tc := range []struct {
		args []string
		want int
	}{{nil, defaultFiles}, {[]string{"--limit=5000"}, mostFiles}} {
		list, err := dispatchedView[sessiondiff.FileList](t, st, append([]string{"files", "--name=alpha", "--query=listed"}, tc.args...)...)
		if err != nil {
			t.Fatal(err)
		}
		if len(list.Files) != tc.want {
			t.Fatalf("%v listed %d files, want %d", tc.args, len(list.Files), tc.want)
		}
	}
}
