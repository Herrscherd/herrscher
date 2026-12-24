package host

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/sessionforge/sessionforgetest"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func commitsRegistry(t *testing.T, st *state.State) *cli.Registry {
	t.Helper()
	reg := cli.NewRegistry(clitext.NewMessages())
	mountTestLeaf(t, reg, func(name func(string) contracts.Name) contracts.LeafNode {
		return sessionCommitsVerb(name, clitext.NewMessages(), fixedLanguage(i18n.English), st)
	})
	return reg
}

func runCommits(t *testing.T, reg *cli.Registry, args ...string) (string, error) {
	t.Helper()
	argv := append([]string{nsSession, "commits"}, args...)
	res, err := reg.Dispatch(t.Context(), argv)
	if err != nil {
		return "", err
	}
	return renderResult(res, reg.WantsJSON(argv))
}

func TestSessionCommitsListsTheBranchCommitsAsJSON(t *testing.T) {
	dir := changesFixtureRepo(t)
	st := sessionforgetest.State(t, dir, "")
	reg := commitsRegistry(t, st)

	out, err := runCommits(t, reg, "--name=alpha", "--json")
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

func TestSessionCommitsLeavesStateUntouched(t *testing.T) {
	dir := changesFixtureRepo(t)
	st := sessionforgetest.State(t, dir, "")
	reg := commitsRegistry(t, st)
	before := sessionsSnapshot(t, st)

	if _, err := runCommits(t, reg, "--name=alpha", "--json"); err != nil {
		t.Fatal(err)
	}

	if after := sessionsSnapshot(t, st); after != before {
		t.Fatalf("session changed:\nbefore %s\nafter  %s", before, after)
	}
}

func TestSessionCommitsRefusesUnknownSession(t *testing.T) {
	st := sessionforgetest.State(t, changesFixtureRepo(t), "")
	reg := commitsRegistry(t, st)

	_, err := runCommits(t, reg, "--name=ghost", "--json")
	var notFound *NotFoundError
	if !errors.As(err, &notFound) {
		t.Fatalf("err = %v, want NotFoundError", err)
	}
}

func TestSessionCommitsRefusesRemoteSession(t *testing.T) {
	dir := changesFixtureRepo(t)
	st := sessionforgetest.State(t, dir, "")
	if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "remote", ChannelID: "chan-remote", Dir: dir, Host: "vps"}, nil); err != nil {
		t.Fatal(err)
	}
	reg := commitsRegistry(t, st)

	_, err := runCommits(t, reg, "--name=remote", "--json")
	if err == nil || !strings.Contains(err.Error(), "its commits cannot be listed from here") {
		t.Fatalf("err = %v, want refusal for a remote session", err)
	}
}

func TestSessionCommitsRefusesAMemberOnAnotherPersonsSession(t *testing.T) {
	st := authzState(t, []state.Session{{Name: "release", Person: "person-chat:sam"}}, map[string]string{"chat:alex": "member"})
	h := authzHubOver(t, st, commitsRegistry(t, st))

	_, err := h.authorize(contracts.WithPrincipal(context.Background(), "chat:alex"), []string{nsSession, "commits", "--name", "release"})
	var denied *accessDeniedError
	if !errors.As(err, &denied) || denied.Refusal.Kind != authz.RefusalOtherPerson {
		t.Fatalf("err = %v, want a refusal because the session belongs to another person", err)
	}
}

func TestSessionCommitsRefusesASessionWithNoDirectory(t *testing.T) {
	st := sessionforgetest.State(t, changesFixtureRepo(t), "")
	if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "nodir", ChannelID: "chan-nodir"}, nil); err != nil {
		t.Fatal(err)
	}
	reg := commitsRegistry(t, st)

	_, err := runCommits(t, reg, "--name=nodir", "--json")
	if err == nil || !strings.Contains(err.Error(), "has no directory to list its commits from") {
		t.Fatalf("err = %v, want the refusal naming the commits for a session with no directory", err)
	}
}
