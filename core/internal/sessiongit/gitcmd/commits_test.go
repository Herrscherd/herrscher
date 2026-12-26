package gitcmd

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/sessiongit"
	"github.com/Herrscherd/herrscher/core/internal/sessiongit/sessiongittest"
)

func runCommits(t *testing.T, st recorded, args ...string) (string, error) {
	t.Helper()
	return dispatched(t, st, append([]string{"commits"}, args...)...)
}

func TestSessionCommitsListsTheBranchCommitsAsJSON(t *testing.T) {
	dir := sessiongittest.Edited(t)
	st := alpha(sessiongit.Session{Dir: dir})

	out, err := runCommits(t, st, "--name=alpha", "--json")
	if err != nil {
		t.Fatal(err)
	}
	var view struct {
		Session   string `json:"session"`
		Base      string `json:"base"`
		MergeBase string `json:"mergeBase"`
		Head      string `json:"head"`
		Total     int    `json:"total"`
		Truncated bool   `json:"truncated"`
		Commits   []struct {
			SHA        string `json:"sha"`
			ShortSHA   string `json:"shortSha"`
			Subject    string `json:"subject"`
			Author     string `json:"author"`
			AuthoredAt string `json:"authoredAt"`
		} `json:"commits"`
	}
	if err := json.Unmarshal([]byte(out), &view); err != nil {
		t.Fatalf("output is not JSON: %v\n%s", err, out)
	}
	if view.Session != "alpha" || view.Base != "main" || view.MergeBase == "" || view.Head == "" {
		t.Fatalf("view = %+v", view)
	}
	if view.Total != 1 || view.Truncated || len(view.Commits) != 1 {
		t.Fatalf("total = %d truncated = %v commits = %+v, want the one branch commit", view.Total, view.Truncated, view.Commits)
	}
	commit := view.Commits[0]
	if commit.Subject != "change" || commit.Author != "t" || commit.SHA != view.Head || !strings.HasPrefix(commit.SHA, commit.ShortSHA) {
		t.Fatalf("commit = %+v", commit)
	}
	if _, err := time.Parse(time.RFC3339, commit.AuthoredAt); err != nil {
		t.Fatalf("authoredAt = %q, want an RFC 3339 instant: %v", commit.AuthoredAt, err)
	}
}

func TestSessionCommitsRefusesUnknownSession(t *testing.T) {
	st := alpha(sessiongit.Session{Dir: sessiongittest.Edited(t)})

	_, err := runCommits(t, st, "--name=ghost", "--json")
	if !errors.Is(err, errNoSuchSession) {
		t.Fatalf("err = %v, want the refusal of an unknown session", err)
	}
}

func TestSessionCommitsRefusesRemoteSession(t *testing.T) {
	dir := sessiongittest.Edited(t)
	st := alpha(sessiongit.Session{Dir: dir})
	st["remote"] = sessiongit.Session{Name: "remote", Dir: dir, Remote: true}

	_, err := runCommits(t, st, "--name=remote", "--json")
	if err == nil || !strings.Contains(err.Error(), "its commits cannot be listed from here") {
		t.Fatalf("err = %v, want refusal for a remote session", err)
	}
}

func TestSessionCommitsRefusesASessionWithNoDirectory(t *testing.T) {
	st := alpha(sessiongit.Session{Dir: sessiongittest.Edited(t)})
	st["nodir"] = sessiongit.Session{Name: "nodir"}

	_, err := runCommits(t, st, "--name=nodir", "--json")
	if err == nil || !strings.Contains(err.Error(), "has no directory to list its commits from") {
		t.Fatalf("err = %v, want the refusal naming the commits for a session with no directory", err)
	}
}
