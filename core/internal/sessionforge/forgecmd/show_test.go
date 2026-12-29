package forgecmd_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	contractsforge "github.com/Herrscherd/herrscher-contracts/forge"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/forge"
	"github.com/Herrscherd/herrscher/core/internal/forge/forgefake"
	"github.com/Herrscherd/herrscher/core/internal/sessionforge/sessionforgetest"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func refusingOpener(t *testing.T) forgeOpener {
	t.Helper()
	return func(context.Context, contracts.ForgeHost, contractsforge.Credentials) (contractsforge.Forge, error) {
		t.Error("session pr show must not open the forge")
		return nil, errors.New("forge opened")
	}
}

func connectedOpener() forgeOpener {
	return func(context.Context, contracts.ForgeHost, contractsforge.Credentials) (contractsforge.Forge, error) {
		return connectionForge{login: "leo"}, nil
	}
}

func unreadableOpener() forgeOpener {
	return func(context.Context, contracts.ForgeHost, contractsforge.Credentials) (contractsforge.Forge, error) {
		return connectionForge{err: errors.New("token revoked")}, nil
	}
}

type connectionForge struct {
	contractsforge.Forge

	login string
	err   error
}

func (f connectionForge) Connection(context.Context) (contractsforge.Connection, error) {
	if f.err != nil {
		return contractsforge.Connection{}, f.err
	}
	return contractsforge.Connection{Login: f.login}, nil
}

func recordedPullRequest() forge.PullRequestRecord {
	return forge.PullRequestRecord{
		Number:       forgefake.Number,
		State:        contracts.PullRequestOpen,
		Draft:        true,
		URL:          "https://forge.example.test/acme/widget/pull/42",
		Revision:     "rev-7",
		HeadSHA:      "0123456789abcdef0123456789abcdef01234567",
		Merge:        contractsforge.MergeStateClean,
		Checks:       contracts.ChecksPassed,
		LatestReview: "review-3",
	}
}

func TestPRShowReportsTheRecordedPullRequest(t *testing.T) {
	st := sessionforgetest.State(t, sessionforgetest.EmptyClone(t), "")
	if err := st.RecordPullRequest("alpha", recordedPullRequest()); err != nil {
		t.Fatal(err)
	}
	reg := prRegistryWithOpener(t, st, connectedOpener())

	out, err := runPR(t, reg, "show", "--name", "alpha", "--json")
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
		"merge":        contractsforge.MergeStateClean.String(),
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
	st := sessionforgetest.State(t, sessionforgetest.EmptyClone(t), "")
	if err := st.RecordPullRequest("alpha", recordedPullRequest()); err != nil {
		t.Fatal(err)
	}
	reg := prRegistryWithOpener(t, st, connectedOpener())

	out, err := runPR(t, reg, "show", "--name", "alpha")
	if err != nil {
		t.Fatalf("show: %v", err)
	}
	if !strings.Contains(out, "#42") || !strings.Contains(out, "https://forge.example.test/acme/widget/pull/42") {
		t.Fatalf("show output %q does not name pull request #42 and its URL", out)
	}
}

func TestPRShowMarksTheConnectedAccountAmongTheReviewersWithSelf(t *testing.T) {
	st := sessionforgetest.State(t, sessionforgetest.EmptyClone(t), "")
	if err := st.RecordPullRequest("alpha", recordedPullRequest()); err != nil {
		t.Fatal(err)
	}
	if err := st.RecordPullRequestReviewers("alpha", forge.PullRequestReviewers{Revision: "rev-7", Known: true, Reviewers: []forge.PullRequestReviewer{
		{Account: "Leo", State: contractsforge.ReviewerApproved},
		{Account: "ana", State: contractsforge.ReviewerChangesRequested},
	}}); err != nil {
		t.Fatal(err)
	}
	needs := sessionforgetest.Needs(st, nil)
	needs.Open = connectedOpener()
	out, err := runPR(t, deskRegistry(t, needs), "show", "--name", "alpha", "--json")
	if err != nil {
		t.Fatalf("show: %v", err)
	}
	var view struct {
		Reviewers []struct {
			Account string `json:"account"`
			Self    *bool  `json:"self"`
		} `json:"reviewers"`
	}
	if err := json.Unmarshal([]byte(out), &view); err != nil {
		t.Fatalf("show output %q is not JSON: %v", out, err)
	}
	if len(view.Reviewers) != 2 || view.Reviewers[0].Self == nil || !*view.Reviewers[0].Self || view.Reviewers[1].Self == nil || *view.Reviewers[1].Self {
		t.Fatalf("show reviewers = %+v, want Leo self true and ana self false (output %s)", view.Reviewers, out)
	}
}

func TestPRShowOmitsSelfWhenTheConnectedAccountIsUnknown(t *testing.T) {
	st := sessionforgetest.State(t, sessionforgetest.EmptyClone(t), "")
	if err := st.RecordPullRequest("alpha", recordedPullRequest()); err != nil {
		t.Fatal(err)
	}
	if err := st.RecordPullRequestReviewers("alpha", forge.PullRequestReviewers{Revision: "rev-7", Known: true, Reviewers: []forge.PullRequestReviewer{
		{Account: "Leo", State: contractsforge.ReviewerApproved},
	}}); err != nil {
		t.Fatal(err)
	}
	out, err := runPR(t, prRegistryWithOpener(t, st, unreadableOpener()), "show", "--name", "alpha", "--json")
	if err != nil {
		t.Fatalf("show: %v", err)
	}
	var view struct {
		Reviewers []map[string]any `json:"reviewers"`
	}
	if err := json.Unmarshal([]byte(out), &view); err != nil {
		t.Fatalf("show output %q is not JSON: %v", out, err)
	}
	if len(view.Reviewers) != 1 {
		t.Fatalf("show reviewers = %v, want one (output %s)", view.Reviewers, out)
	}
	if _, present := view.Reviewers[0]["self"]; present {
		t.Fatalf("show named self with the account unknown: %s", out)
	}
}

func TestPRShowLeavesReviewersOutWhenTheyWereNeverRead(t *testing.T) {
	st := sessionforgetest.State(t, sessionforgetest.EmptyClone(t), "")
	if err := st.RecordPullRequest("alpha", recordedPullRequest()); err != nil {
		t.Fatal(err)
	}
	out, err := runPR(t, prRegistryWithOpener(t, st, unreadableOpener()), "show", "--name", "alpha", "--json")
	if err != nil {
		t.Fatalf("show: %v", err)
	}
	var view map[string]json.RawMessage
	if err := json.Unmarshal([]byte(out), &view); err != nil {
		t.Fatalf("show output %q is not JSON: %v", out, err)
	}
	if raw, present := view["reviewers"]; present {
		t.Fatalf("show named reviewers %s though they were never read: %s", raw, out)
	}
}

func TestPRShowGivesNoReviewersWhenTheReadFoundNone(t *testing.T) {
	st := sessionforgetest.State(t, sessionforgetest.EmptyClone(t), "")
	if err := st.RecordPullRequest("alpha", recordedPullRequest()); err != nil {
		t.Fatal(err)
	}
	if err := st.RecordPullRequestReviewers("alpha", forge.PullRequestReviewers{Revision: "rev-7", Known: true}); err != nil {
		t.Fatal(err)
	}
	out, err := runPR(t, prRegistryWithOpener(t, st, unreadableOpener()), "show", "--name", "alpha", "--json")
	if err != nil {
		t.Fatalf("show: %v", err)
	}
	var view map[string]json.RawMessage
	if err := json.Unmarshal([]byte(out), &view); err != nil {
		t.Fatalf("show output %q is not JSON: %v", out, err)
	}
	if raw := string(view["reviewers"]); raw != "[]" {
		t.Fatalf("show reviewers = %q, want an empty list read and found none (output %s)", raw, out)
	}
}

func TestPRShowSaysNothingIsRecorded(t *testing.T) {
	st := sessionforgetest.State(t, sessionforgetest.EmptyClone(t), "")
	reg := prRegistryWithOpener(t, st, refusingOpener(t))

	out, err := runPR(t, reg, "show", "--name", "alpha")
	if err != nil {
		t.Fatalf("show without a record: %v", err)
	}
	if !strings.Contains(out, "no pull request recorded for session alpha") {
		t.Fatalf("show output %q does not say that nothing is recorded", out)
	}
	jsonOut, err := runPR(t, reg, "show", "--name", "alpha", "--json")
	if err != nil {
		t.Fatalf("show --json without a record: %v", err)
	}
	if strings.TrimSpace(jsonOut) != `{"recorded":false}` {
		t.Fatalf("show --json without a record = %q, want {\"recorded\":false}", jsonOut)
	}
}

func TestPRShowRefusesAnUnknownSession(t *testing.T) {
	st := sessionforgetest.State(t, sessionforgetest.EmptyClone(t), "")
	reg := prRegistryWithOpener(t, st, refusingOpener(t))

	if _, err := runPR(t, reg, "show", "--name", "ghost"); err == nil {
		t.Fatal("show of an unknown session succeeded, want a not-found error")
	}
}

type countingAnnouncer struct{ announced *int }

func (countingAnnouncer) Ready() bool { return true }

func (c countingAnnouncer) Announce(string, contracts.Notice) { *c.announced++ }

func TestPRShowWritesNoStateAndNotifiesNobody(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	st := state.NewState(path)
	if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "alpha", ChannelID: "chan-alpha", Dir: sessionforgetest.EmptyClone(t)}, nil); err != nil {
		t.Fatal(err)
	}
	if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "beta", ChannelID: "chan-beta"}, nil); err != nil {
		t.Fatal(err)
	}
	if err := st.RecordPullRequest("alpha", recordedPullRequest()); err != nil {
		t.Fatal(err)
	}
	notified := 0
	needs := sessionforgetest.Needs(st, nil)
	needs.Open = connectedOpener()
	needs.Announcer = countingAnnouncer{&notified}
	reg := deskRegistry(t, needs)

	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, argv := range [][]string{
		{"show", "--name", "alpha", "--json"},
		{"show", "--name", "alpha"},
		{"show", "--name", "beta", "--json"},
		{"show", "--name", "beta"},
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

func TestPRShowOmitsTheHeadSHAWhenTheRecordHoldsNone(t *testing.T) {
	st := sessionforgetest.State(t, sessionforgetest.EmptyClone(t), "")
	record := recordedPullRequest()
	record.HeadSHA = ""
	if err := st.RecordPullRequest("alpha", record); err != nil {
		t.Fatal(err)
	}
	out, err := runPR(t, prRegistryWithOpener(t, st, unreadableOpener()), "show", "--name", "alpha", "--json")
	if err != nil {
		t.Fatalf("show: %v", err)
	}
	var view map[string]json.RawMessage
	if err := json.Unmarshal([]byte(out), &view); err != nil {
		t.Fatalf("show output %q is not JSON: %v", out, err)
	}
	if raw, present := view["headSha"]; present {
		t.Fatalf("show named headSha %s though the record holds none: %s", raw, out)
	}
}

func TestPRShowLeavesLineCountsOutWhenTheForgeGaveNone(t *testing.T) {
	st := sessionforgetest.State(t, sessionforgetest.EmptyClone(t), "")
	if err := st.RecordPullRequest("alpha", recordedPullRequest()); err != nil {
		t.Fatal(err)
	}
	out, err := runPR(t, prRegistryWithOpener(t, st, unreadableOpener()), "show", "--name", "alpha", "--json")
	if err != nil {
		t.Fatalf("show: %v", err)
	}
	var view map[string]json.RawMessage
	if err := json.Unmarshal([]byte(out), &view); err != nil {
		t.Fatalf("show output %q is not JSON: %v", out, err)
	}
	for _, key := range []string{"added", "removed"} {
		if raw, present := view[key]; present {
			t.Fatalf("show named %s = %s though the forge gave none: %s", key, raw, out)
		}
	}
}

func TestPRShowGivesZeroLineCountsWhenTheForgeSaidZero(t *testing.T) {
	st := sessionforgetest.State(t, sessionforgetest.EmptyClone(t), "")
	zero := 0
	seven := 7
	record := recordedPullRequest()
	record.Added = &zero
	record.Removed = &seven
	if err := st.RecordPullRequest("alpha", record); err != nil {
		t.Fatal(err)
	}
	out, err := runPR(t, prRegistryWithOpener(t, st, unreadableOpener()), "show", "--name", "alpha", "--json")
	if err != nil {
		t.Fatalf("show: %v", err)
	}
	var view map[string]json.RawMessage
	if err := json.Unmarshal([]byte(out), &view); err != nil {
		t.Fatalf("show output %q is not JSON: %v", out, err)
	}
	if raw := string(view["added"]); raw != "0" {
		t.Fatalf("show added = %q, want 0 as the forge said (output %s)", raw, out)
	}
	if raw := string(view["removed"]); raw != "7" {
		t.Fatalf("show removed = %q, want 7 as the forge said (output %s)", raw, out)
	}
}
