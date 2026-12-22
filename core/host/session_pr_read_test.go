package host

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/reviewloop"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func inboxState(t *testing.T) *state.State {
	t.Helper()
	st, err := state.LoadState(filepath.Join(t.TempDir(), "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"alpha", "beta", "gamma", "delta", "epsilon"} {
		if err := st.AddSessionInSlot(state.Session{Person: state.LocalPersonID, Name: name, ChannelID: "chan-" + name, Dir: t.TempDir()}, nil); err != nil {
			t.Fatal(err)
		}
	}
	records := map[string]state.PullRequestRecord{
		"alpha":   {Number: 11, State: contracts.PullRequestOpen, URL: "https://forge.example.test/acme/widget/pull/11", Merge: contracts.MergeStateClean, Checks: contracts.ChecksPassed, Author: "shan-bot", LatestReview: "review-2"},
		"beta":    {Number: 12, State: contracts.PullRequestOpen, Draft: true, Merge: contracts.MergeStateDraft},
		"gamma":   {Number: 13, State: contracts.PullRequestClosed, Merge: contracts.MergeStateClean},
		"epsilon": {Number: 15, State: contracts.PullRequestOpen, Merge: contracts.MergeStateBlocked, Author: "shan-bot"},
	}
	for name, record := range records {
		if err := st.RecordPullRequest(name, record); err != nil {
			t.Fatal(err)
		}
	}
	return st
}

type inboxRow struct {
	Session    string `json:"session"`
	Number     int    `json:"number"`
	Author     string `json:"author"`
	AwaitsUser bool   `json:"awaitsUser"`
}

func TestPRInboxListsOpenRecordedPullRequestsAwaitingTheUserFirst(t *testing.T) {
	st := inboxState(t)
	reg := prRegistry(t, st, refusingOpener(t))

	out, err := runPR(t, reg, verbPRInbox, "--json")
	if err != nil {
		t.Fatalf("inbox: %v", err)
	}
	var rows []inboxRow
	if err := json.Unmarshal([]byte(out), &rows); err != nil {
		t.Fatalf("inbox %q does not decode: %v", out, err)
	}
	want := []inboxRow{
		{Session: "alpha", Number: 11, Author: "shan-bot", AwaitsUser: true},
		{Session: "beta", Number: 12, AwaitsUser: false},
		{Session: "epsilon", Number: 15, Author: "shan-bot", AwaitsUser: false},
	}
	if len(rows) != len(want) {
		t.Fatalf("inbox rows = %+v, want %+v", rows, want)
	}
	for index := range want {
		if rows[index] != want[index] {
			t.Fatalf("inbox row %d = %+v, want %+v", index, rows[index], want[index])
		}
	}
}

func TestPRInboxIsEmptyWithoutAnOpenRecordedPullRequest(t *testing.T) {
	st, err := state.LoadState(filepath.Join(t.TempDir(), "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	reg := prRegistry(t, st, refusingOpener(t))

	out, err := runPR(t, reg, verbPRInbox, "--json")
	if err != nil {
		t.Fatalf("inbox: %v", err)
	}
	if out != "[]" {
		t.Fatalf("inbox = %q, want an empty array", out)
	}
}

func TestPRInboxHidesSessionsOutsideTheCallersLineage(t *testing.T) {
	st := inboxState(t)
	ctx := withPrincipal(authz.SessionPrincipal("alpha"))
	pr := sessionPRs{store: st}

	res, err := pr.inbox(ctx, contracts.Input{})
	if err != nil {
		t.Fatalf("inbox: %v", err)
	}
	var rows []inboxRow
	raw, err := cli.Plain(res, nil)
	if err != nil {
		t.Fatalf("inbox render: %v", err)
	}
	if err := json.Unmarshal([]byte(raw), &rows); err != nil {
		t.Fatalf("inbox %q does not decode: %v", raw, err)
	}
	if len(rows) != 1 || rows[0].Session != "alpha" {
		t.Fatalf("inbox seen from alpha = %+v, want only alpha", rows)
	}
}

func TestAwaitsUserIsTheReadyToMergeRule(t *testing.T) {
	cases := []struct {
		name   string
		record state.PullRequestRecord
		want   bool
	}{
		{"clean and ready", state.PullRequestRecord{Draft: false, Merge: contracts.MergeStateClean}, true},
		{"draft stays with the agent", state.PullRequestRecord{Draft: true, Merge: contracts.MergeStateClean}, false},
		{"blocked waits on checks or reviews", state.PullRequestRecord{Merge: contracts.MergeStateBlocked}, false},
		{"conflicting waits on the agent", state.PullRequestRecord{Merge: contracts.MergeStateConflicting}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := awaitsUser(tc.record); got != tc.want {
				t.Fatalf("awaitsUser = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestPRRecordKeepsTheAuthorOfThePullRequest(t *testing.T) {
	pull := contracts.PullRequest{Ref: mustRef(t), Author: contracts.ForgeActor{Login: "shan-bot"}}
	if got := state.NewPullRequestRecord(prTestNumber, pull).Author; got != "shan-bot" {
		t.Fatalf("author = %q, want shan-bot", got)
	}
}

func mustRef(t *testing.T) contracts.PullRequestRef {
	t.Helper()
	ref, err := contracts.NewPullRequestRef(prRepoRef(t), prTestNumber)
	if err != nil {
		t.Fatal(err)
	}
	return ref
}

func TestPRFileResolvesAFileOfTheWorktreeWithItsLine(t *testing.T) {
	dir := prFixtureRepo(t)
	if err := os.MkdirAll(filepath.Join(dir, "pkg"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "pkg", "a.go"), []byte("package pkg\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	reg := prRegistry(t, prState(t, dir, ""), refusingOpener(t))

	out, err := runPR(t, reg, verbPRFile, "--name", "alpha", "--path", "pkg/a.go", "--line", "7", "--json")
	if err != nil {
		t.Fatalf("file: %v", err)
	}
	var view prFileView
	if err := json.Unmarshal([]byte(out), &view); err != nil {
		t.Fatalf("file %q does not decode: %v", out, err)
	}
	if view.Path != "pkg/a.go" || view.Line != 7 || view.Host != state.LocalHost || view.Session != "alpha" {
		t.Fatalf("file view = %+v", view)
	}
	resolved, err := filepath.EvalSymlinks(filepath.Join(dir, "pkg", "a.go"))
	if err != nil {
		t.Fatal(err)
	}
	if view.Absolute != resolved {
		t.Fatalf("absolute = %q, want %q", view.Absolute, resolved)
	}
}

func TestPRFileDefaultsToTheFirstLine(t *testing.T) {
	dir := prFixtureRepo(t)
	if err := os.WriteFile(filepath.Join(dir, "a.go"), []byte("package a\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	reg := prRegistry(t, prState(t, dir, ""), refusingOpener(t))

	out, err := runPR(t, reg, verbPRFile, "--name", "alpha", "--path", "a.go", "--json")
	if err != nil {
		t.Fatalf("file: %v", err)
	}
	var view prFileView
	if err := json.Unmarshal([]byte(out), &view); err != nil {
		t.Fatal(err)
	}
	if view.Line != defaultFileLine {
		t.Fatalf("line = %d, want %d", view.Line, defaultFileLine)
	}
}

func TestPRFileRefusesPathsThatLeaveTheWorktree(t *testing.T) {
	dir := prFixtureRepo(t)
	outside := filepath.Join(t.TempDir(), "secret.txt")
	if err := os.WriteFile(outside, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(dir, "link.txt")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(t.TempDir(), filepath.Join(dir, "outdir")); err != nil {
		t.Fatal(err)
	}
	reg := prRegistry(t, prState(t, dir, ""), refusingOpener(t))

	for _, path := range []string{"../secret.txt", "/etc/passwd", "link.txt", "outdir/secret.txt", "missing.go", ""} {
		if _, err := runPR(t, reg, verbPRFile, "--name", "alpha", "--path", path, "--json"); err == nil {
			t.Fatalf("file %q was resolved, want a refusal", path)
		}
	}
}

func TestPRFileRefusesALineBelowOne(t *testing.T) {
	dir := prFixtureRepo(t)
	if err := os.WriteFile(filepath.Join(dir, "a.go"), []byte("package a\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	reg := prRegistry(t, prState(t, dir, ""), refusingOpener(t))

	for _, line := range []string{"0", "-3", "x"} {
		if _, err := runPR(t, reg, verbPRFile, "--name", "alpha", "--path", "a.go", "--line", line, "--json"); err == nil {
			t.Fatalf("line %q was accepted", line)
		}
	}
}

func TestPRCommitsListsTheCommitsAheadOfTheBase(t *testing.T) {
	dir := prFixtureRepo(t)
	reg := prRegistry(t, prState(t, dir, ""), refusingOpener(t))

	out, err := runPR(t, reg, verbPRCommits, "--name", "alpha", "--json")
	if err != nil {
		t.Fatalf("commits: %v", err)
	}
	var commits []gitCommitView
	if err := json.Unmarshal([]byte(out), &commits); err != nil {
		t.Fatalf("commits %q does not decode: %v", out, err)
	}
	if len(commits) != 1 {
		t.Fatalf("commits = %+v, want the one commit above master", commits)
	}
}

func TestPRCommentsFlagTheTrustedReviewers(t *testing.T) {
	t.Setenv(envReviewAuthors, "bo")
	dir := prFixtureRepo(t)
	st := prState(t, dir, "")
	if err := st.RecordPullRequest("alpha", state.PullRequestRecord{Number: 42, State: contracts.PullRequestOpen}); err != nil {
		t.Fatal(err)
	}
	fake := &fakePRForge{
		pullRequest: prNumbered(t),
		threadPages: [][]contracts.ReviewThread{{
			{Path: "open.go", Line: 2, Comments: []contracts.ReviewComment{{Author: contracts.ForgeActor{Login: "bo"}, Body: "fix"}, {Author: contracts.ForgeActor{Login: "stranger"}, Body: "hi"}}},
		}},
	}
	reg := prRegistry(t, st, prForgeOpener(fake))

	out, err := runPR(t, reg, verbPRComments, "--name", "alpha", "--json")
	if err != nil {
		t.Fatalf("comments: %v", err)
	}
	var threads []prThreadView
	if err := json.Unmarshal([]byte(out), &threads); err != nil {
		t.Fatal(err)
	}
	comments := threads[0].Comments
	if !comments[0].Reviewer || comments[1].Reviewer {
		t.Fatalf("reviewer flags = %v, %v, want true then false", comments[0].Reviewer, comments[1].Reviewer)
	}
	if !reviewloop.NewTrust(map[string]bool{"bo": true}).Trusts(contracts.ReviewComment{Author: contracts.ForgeActor{Login: "bo"}}) {
		t.Fatal("trust fixture does not trust bo")
	}
}
