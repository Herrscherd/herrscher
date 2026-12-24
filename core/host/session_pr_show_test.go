package host

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/forge/forgefake"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/forge"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func showState(t *testing.T, dir string) (*state.State, string) {
	t.Helper()
	registerTestForgeHost(t)
	t.Helper()
	path := filepath.Join(t.TempDir(), "state.json")
	st, err := state.LoadState(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "alpha", ChannelID: "chan-alpha", Dir: dir}, nil); err != nil {
		t.Fatal(err)
	}
	return st, path
}

func showRegistry(t *testing.T, st *state.State, opener sessionOpener, notices *sessionNotices) *cli.Registry {
	t.Helper()
	registerTestForgeHost(t)
	t.Helper()
	reg := cli.NewRegistry(clitext.NewMessages())
	if err := addSessionPRVerbs(reg, clitext.NewMessages(), fixedLanguage(i18n.English), st, coveringGate(t, prFixtureRepository), opener, notices, nil, nil); err != nil {
		t.Fatal(err)
	}
	return reg
}

func refusingOpener(t *testing.T) sessionOpener {
	t.Helper()
	return func(context.Context, contracts.ForgeHost, contracts.ForgeCredentials) (contracts.Forge, error) {
		t.Error("session pr show must not open the forge")
		return nil, errors.New("forge opened")
	}
}

func recordedPullRequest() forge.PullRequestRecord {
	return forge.PullRequestRecord{
		Number:       forgefake.Number,
		State:        contracts.PullRequestOpen,
		Draft:        true,
		URL:          "https://forge.example.test/acme/widget/pull/42",
		Revision:     "rev-7",
		HeadSHA:      "0123456789abcdef0123456789abcdef01234567",
		Merge:        contracts.MergeStateClean,
		Checks:       contracts.ChecksPassed,
		LatestReview: "review-3",
	}
}

func TestPRShowReportsTheRecordedPullRequestWithoutTheForge(t *testing.T) {
	st, _ := showState(t, originedRepo(t))
	if err := st.RecordPullRequest("alpha", recordedPullRequest()); err != nil {
		t.Fatal(err)
	}
	reg := showRegistry(t, st, refusingOpener(t), nil)

	out, err := runPR(t, reg, verbPRShow, "--name", "alpha", "--json")
	if err != nil {
		t.Fatalf("show: %v", err)
	}
	var view map[string]any
	if err := json.Unmarshal([]byte(out), &view); err != nil {
		t.Fatalf("show output %q is not JSON: %v", out, err)
	}
	want := map[string]any{
		"recorded":     true,
		"number":       float64(forgefake.Number),
		"url":          "https://forge.example.test/acme/widget/pull/42",
		"state":        clitext.PullRequestStateID(contracts.PullRequestOpen),
		"draft":        true,
		"merge":        contracts.MergeStateClean.String(),
		"checks":       contracts.ChecksPassed.String(),
		"headSha":      "0123456789abcdef0123456789abcdef01234567",
		"revision":     "rev-7",
		"latestReview": "review-3",
	}
	for key, value := range want {
		if view[key] != value {
			t.Fatalf("show %s = %v, want %v (output %s)", key, view[key], value, out)
		}
	}
}

func TestPRShowTextNamesTheRecordedPullRequest(t *testing.T) {
	st, _ := showState(t, originedRepo(t))
	if err := st.RecordPullRequest("alpha", recordedPullRequest()); err != nil {
		t.Fatal(err)
	}
	reg := showRegistry(t, st, refusingOpener(t), nil)

	out, err := runPR(t, reg, verbPRShow, "--name", "alpha")
	if err != nil {
		t.Fatalf("show: %v", err)
	}
	if !strings.Contains(out, "#42") || !strings.Contains(out, "https://forge.example.test/acme/widget/pull/42") {
		t.Fatalf("show output %q does not name pull request #42 and its URL", out)
	}
}

func TestPRShowSaysNothingIsRecorded(t *testing.T) {
	st, _ := showState(t, originedRepo(t))
	reg := showRegistry(t, st, refusingOpener(t), nil)

	out, err := runPR(t, reg, verbPRShow, "--name", "alpha")
	if err != nil {
		t.Fatalf("show without a record: %v", err)
	}
	if !strings.Contains(out, "no pull request recorded for session alpha") {
		t.Fatalf("show output %q does not say that nothing is recorded", out)
	}
	jsonOut, err := runPR(t, reg, verbPRShow, "--name", "alpha", "--json")
	if err != nil {
		t.Fatalf("show --json without a record: %v", err)
	}
	if strings.TrimSpace(jsonOut) != `{"recorded":false}` {
		t.Fatalf("show --json without a record = %q, want {\"recorded\":false}", jsonOut)
	}
}

func TestPRShowRefusesAnUnknownSession(t *testing.T) {
	st, _ := showState(t, originedRepo(t))
	reg := showRegistry(t, st, refusingOpener(t), nil)

	if _, err := runPR(t, reg, verbPRShow, "--name", "ghost"); err == nil {
		t.Fatal("show of an unknown session succeeded, want a not-found error")
	}
}

func TestPRShowWritesNoStateAndNotifiesNobody(t *testing.T) {
	st, path := showState(t, originedRepo(t))
	if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "beta", ChannelID: "chan-beta"}, nil); err != nil {
		t.Fatal(err)
	}
	if err := st.RecordPullRequest("alpha", recordedPullRequest()); err != nil {
		t.Fatal(err)
	}
	notified := 0
	notices := &sessionNotices{publish: func(string, contracts.Event) { notified++ }}
	reg := showRegistry(t, st, refusingOpener(t), notices)

	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, argv := range [][]string{
		{verbPRShow, "--name", "alpha", "--json"},
		{verbPRShow, "--name", "alpha"},
		{verbPRShow, "--name", "beta", "--json"},
		{verbPRShow, "--name", "beta"},
	} {
		if _, err = runPR(t, reg, argv...); err != nil {
			t.Fatalf("show %v: %v", argv, err)
		}
	}
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, after) {
		t.Fatal("session pr show rewrote the state file")
	}
	if notified != 0 {
		t.Fatalf("session pr show published %d notices, want none", notified)
	}
}
