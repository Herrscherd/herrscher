package gitcmd

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/gitenv/gitenvtest"
	"github.com/Herrscherd/herrscher/core/internal/sessionforge/sessionforgetest"
	"github.com/Herrscherd/herrscher/core/internal/sessiongit"
	"github.com/Herrscherd/herrscher/core/internal/sessiongit/sessiongittest"
)

func runChanges(t *testing.T, st recorded, args ...string) (string, error) {
	t.Helper()
	return dispatched(t, st, append([]string{"changes"}, args...)...)
}

func TestSessionChangesReportsCommittedAndUncommittedDiff(t *testing.T) {
	dir := sessiongittest.Edited(t)
	st := alpha(sessiongit.Session{Dir: dir})

	out, err := runChanges(t, st, "--name=alpha", "--json")
	if err != nil {
		t.Fatal(err)
	}
	var view struct {
		Session   string `json:"session"`
		Base      string `json:"base"`
		MergeBase string `json:"mergeBase"`
		Head      string `json:"head"`
		Files     []struct {
			Path   string `json:"path"`
			Status string `json:"status"`
			Added  int    `json:"added"`
		} `json:"files"`
		Totals struct {
			Files int `json:"files"`
			Added int `json:"added"`
		} `json:"totals"`
		Truncated bool `json:"truncated"`
	}
	if err := json.Unmarshal([]byte(out), &view); err != nil {
		t.Fatalf("output is not JSON: %v\n%s", err, out)
	}
	if view.Session != "alpha" || view.Base != "main" || view.MergeBase == "" || view.Head == "" {
		t.Fatalf("view = %+v", view)
	}
	if len(view.Files) != 1 || view.Files[0].Path != "frame.go" || view.Files[0].Status != "modified" {
		t.Fatalf("files = %+v", view.Files)
	}
	if view.Totals.Files != 1 || view.Totals.Added < 1 || view.Truncated {
		t.Fatalf("totals = %+v truncated = %v", view.Totals, view.Truncated)
	}
}

func TestSessionChangesRefusesUnknownSession(t *testing.T) {
	st := alpha(sessiongit.Session{Dir: sessiongittest.Edited(t)})

	_, err := runChanges(t, st, "--name=ghost", "--json")
	if !errors.Is(err, errNoSuchSession) {
		t.Fatalf("err = %v, want the refusal of an unknown session", err)
	}
}

func TestSessionChangesRefusesRemoteSession(t *testing.T) {
	dir := sessiongittest.Edited(t)
	st := alpha(sessiongit.Session{Dir: dir})
	st["remote"] = sessiongit.Session{Name: "remote", Dir: dir, Remote: true}

	_, err := runChanges(t, st, "--name=remote", "--json")
	if err == nil || !strings.Contains(err.Error(), "another machine") {
		t.Fatalf("err = %v, want refusal for a remote session", err)
	}
}

func TestSessionChangesRefusesSessionWithoutDirectory(t *testing.T) {
	st := alpha(sessiongit.Session{Dir: sessiongittest.Edited(t)})
	st["bare"] = sessiongit.Session{Name: "bare"}

	_, err := runChanges(t, st, "--name=bare", "--json")
	if err == nil || !strings.Contains(err.Error(), "no directory") {
		t.Fatalf("err = %v, want refusal for a session without directory", err)
	}
}

func TestSessionChangesReportsGitFailureInItsOwnWords(t *testing.T) {
	plain := t.TempDir()
	st := alpha(sessiongit.Session{Dir: sessiongittest.Edited(t)})
	st["plain"] = sessiongit.Session{Name: "plain", Dir: plain}

	_, err := runChanges(t, st, "--name=plain", "--json")
	if err == nil || !strings.Contains(err.Error(), "git could not read") {
		t.Fatalf("err = %v, want keyed git failure", err)
	}
}

func TestSessionChangesFingerprintIsTheHashRevertAccepts(t *testing.T) {
	dir := sessiongittest.Edited(t)
	st := alpha(sessiongit.Session{Dir: dir})

	out, err := runChanges(t, st, "--name=alpha", "--json")
	if err != nil {
		t.Fatal(err)
	}
	var view struct {
		Files []struct {
			Path        string `json:"path"`
			Fingerprint string `json:"fingerprint"`
		} `json:"files"`
	}
	if err := json.Unmarshal([]byte(out), &view); err != nil {
		t.Fatalf("output is not JSON: %v\n%s", err, out)
	}
	if len(view.Files) != 1 || view.Files[0].Path != "frame.go" {
		t.Fatalf("files = %+v", view.Files)
	}
	fingerprint := view.Files[0].Fingerprint
	if want := gitenvtest.Git(t, dir, "hash-object", "--", "frame.go"); fingerprint != want {
		t.Fatalf("fingerprint = %q, want %q", fingerprint, want)
	}
	if _, err := dispatched(t, st, "revert", "--name=alpha", "--path=frame.go", "--hash="+fingerprint); err != nil {
		t.Fatalf("revert refused the reported fingerprint: %v", err)
	}
}

func TestSessionChangesGivesTheHeadSHAOnlyWhenTheWorktreeIsClean(t *testing.T) {
	dir := sessiongittest.Edited(t)
	st := alpha(sessiongit.Session{Dir: dir})

	dirtyOut, err := runChanges(t, st, "--name=alpha", "--json")
	if err != nil {
		t.Fatal(err)
	}
	if headSHAIn(t, dirtyOut) != "" {
		t.Fatalf("headSha with an uncommitted change = %q, want none", headSHAIn(t, dirtyOut))
	}

	sessionforgetest.Commit(t, dir, "v4\n")
	cleanOut, err := runChanges(t, st, "--name=alpha", "--json")
	if err != nil {
		t.Fatal(err)
	}
	head := gitenvtest.Git(t, dir, "rev-parse", "HEAD")
	if got := headSHAIn(t, cleanOut); got != head {
		t.Fatalf("headSha = %q, want the HEAD the diff was read at %q", got, head)
	}
}

func headSHAIn(t *testing.T, out string) string {
	t.Helper()
	var view struct {
		HeadSHA string `json:"headSha"`
	}
	if err := json.Unmarshal([]byte(out), &view); err != nil {
		t.Fatalf("output is not JSON: %v\n%s", err, out)
	}
	return view.HeadSHA
}
