package host

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/obs"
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
	for name := range records {
		if err := st.RecordPullRequest(name, records[name]); err != nil {
			t.Fatal(err)
		}
	}
	if err := st.RecordPullRequestReviewers("alpha", state.PullRequestReviewers{Known: true}); err != nil {
		t.Fatal(err)
	}
	return st
}

type inboxRow struct {
	Host       string `json:"host"`
	Session    string `json:"session"`
	Number     int    `json:"number"`
	Author     string `json:"author"`
	AwaitsUser bool   `json:"awaitsUser"`
}

func twoPersonState(t *testing.T) *state.State {
	t.Helper()
	st, err := state.LoadState(filepath.Join(t.TempDir(), "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	for _, person := range []string{"ana", "bob"} {
		if err := st.AddPerson(state.Person{ID: person, Name: person, Identities: []string{person}}); err != nil {
			t.Fatal(err)
		}
	}
	for name, person := range map[string]string{"alpha": "ana", "beta": "bob"} {
		if err := st.AddSessionInSlot(state.Session{Person: person, Name: name, ChannelID: "chan-" + name, Dir: t.TempDir()}, nil); err != nil {
			t.Fatal(err)
		}
		record := state.PullRequestRecord{Number: 40 + len(name), State: contracts.PullRequestOpen, Merge: contracts.MergeStateClean, Checks: contracts.ChecksPassed}
		if err := st.RecordPullRequest(name, record); err != nil {
			t.Fatal(err)
		}
	}
	return st
}

func anaAs(holder authz.Holder) context.Context {
	ctx := withPrincipal(authz.Principal{ID: "ana"})
	return withCallerHolder(ctx, holder)
}

func TestPRInboxHidesAnotherPersonsSessionsFromAMember(t *testing.T) {
	st := twoPersonState(t)
	pr := sessionPRs{store: st}

	res, err := pr.inbox(anaAs(authz.Human(authz.RoleMember)), contracts.Input{})
	if err != nil {
		t.Fatalf("inbox: %v", err)
	}
	raw, err := renderResult(res, true)
	if err != nil {
		t.Fatalf("inbox render: %v", err)
	}
	var rows []inboxRow
	if err := json.Unmarshal([]byte(raw), &rows); err != nil {
		t.Fatalf("inbox %q does not decode: %v", raw, err)
	}
	if len(rows) != 1 || rows[0].Session != "alpha" {
		t.Fatalf("inbox seen by ana = %+v, want only alpha", rows)
	}
}

func TestPRInboxShowsEverySessionToTheOwner(t *testing.T) {
	st := twoPersonState(t)
	pr := sessionPRs{store: st}

	res, err := pr.inbox(anaAs(authz.Human(authz.RoleOwner)), contracts.Input{})
	if err != nil {
		t.Fatalf("inbox: %v", err)
	}
	raw, err := renderResult(res, true)
	if err != nil {
		t.Fatalf("inbox render: %v", err)
	}
	var rows []inboxRow
	if err := json.Unmarshal([]byte(raw), &rows); err != nil {
		t.Fatalf("inbox %q does not decode: %v", raw, err)
	}
	if len(rows) != 2 {
		t.Fatalf("inbox seen by the owner = %+v, want alpha and beta", rows)
	}
}

func TestApproveListHidesAnotherPersonsApprovalsFromAMember(t *testing.T) {
	st := twoPersonState(t)
	approvals := newApprovalTableWithNoMountedLeaf(io.Discard)
	for _, session := range []string{"alpha", "beta"} {
		approvals.m[session] = &pendingApproval{id: session, session: session, req: approval.Request{Tool: "shell"}, asked: time.Now(), deadline: time.Now().Add(time.Hour)}
	}
	list := approveListRun(st, approvals, &sessionTable{}, newAccessRig(t, st).access, cli.NewRegistry(clitext.NewMessages()).Index())

	if seen := listedApprovalSessions(anaAs(authz.Human(authz.RoleMember)), t, list); len(seen) != 1 || seen[0] != "alpha" {
		t.Fatalf("approve list seen by a member of ana = %v, want only alpha, the approval of his own session", seen)
	}
	if seen := listedApprovalSessions(anaAs(authz.Human(authz.RoleOperator)), t, list); len(seen) != 2 {
		t.Fatalf("approve list seen by an operator of ana = %v, want alpha and beta, both unbound to a person", seen)
	}
	if owner := listedApprovalSessions(anaAs(authz.Human(authz.RoleOwner)), t, list); len(owner) != 2 {
		t.Fatalf("approve list seen by the owner = %v, want alpha and beta", owner)
	}
}

func listedApprovalSessions(ctx context.Context, t *testing.T, list func(context.Context, contracts.Input) (contracts.Result, error)) []string {
	t.Helper()
	res, err := list(ctx, contracts.Input{JSON: true})
	if err != nil {
		t.Fatalf("approve list: %v", err)
	}
	raw, err := renderResult(res, true)
	if err != nil {
		t.Fatalf("approve list render: %v", err)
	}
	var pending []PendingApproval
	if err := json.Unmarshal([]byte(raw), &pending); err != nil {
		t.Fatalf("approve list %q does not decode: %v", raw, err)
	}
	sessions := make([]string, 0, len(pending))
	for _, entry := range pending {
		sessions = append(sessions, entry.Session)
	}
	return sessions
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
		{Host: state.LocalHost, Session: "alpha", Number: 11, Author: "shan-bot", AwaitsUser: true},
		{Host: state.LocalHost, Session: "beta", Number: 12, AwaitsUser: false},
		{Host: state.LocalHost, Session: "epsilon", Number: 15, Author: "shan-bot", AwaitsUser: false},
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
	raw, err := renderResult(res, true)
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

func reviewersAt(revision contracts.Revision, reviewers ...state.PullRequestReviewer) state.PullRequestReviewers {
	return state.PullRequestReviewers{Revision: revision, Known: true, Reviewers: reviewers}
}

func reviewerIn(account string, reviewerState contracts.ReviewerState) state.PullRequestReviewer {
	return state.PullRequestReviewer{Account: account, State: reviewerState}
}

func TestAwaitsUserFollowsAnApprovalAcrossAPush(t *testing.T) {
	ready := state.PullRequestRecord{Revision: "r1", Merge: contracts.MergeStateClean, Checks: contracts.ChecksPassed}
	pushed := state.PullRequestRecord{Revision: "r2", Merge: contracts.MergeStateClean, Checks: contracts.ChecksPassed}
	approved := reviewerIn("ana", contracts.ReviewerApproved)
	staleApproval := state.PullRequestReviewer{Account: "ana", State: contracts.ReviewerApproved, Stale: true}
	if !awaitsUser(ready, reviewersAt("r1", approved)) {
		t.Fatal("an approval on the head must make the pull request ready")
	}
	if awaitsUser(pushed, reviewersAt("r2", staleApproval)) {
		t.Fatal("a reread after a push must not count the approval on the previous head")
	}
	if !awaitsUser(pushed, reviewersAt("r2", approved)) {
		t.Fatal("an approval on the new head must make the pull request ready again")
	}
}

func reviewedRecord(record state.PullRequestRecord, commit string, reviewState state.AgentReviewState) state.PullRequestRecord {
	record.HeadSHA = verdictRecordedHead
	record.Review = &state.AgentReview{Commit: commit, State: reviewState}
	return record
}

func TestAwaitsUserIsTheReadyToMergeRule(t *testing.T) {
	ready := state.PullRequestRecord{Revision: "r1", Merge: contracts.MergeStateClean, Checks: contracts.ChecksPassed}
	approvedAt := reviewersAt("r1", reviewerIn("ana", contracts.ReviewerApproved))
	cases := []struct {
		name      string
		record    state.PullRequestRecord
		reviewers state.PullRequestReviewers
		want      bool
	}{
		{"clean and ready with current reviewers", ready, approvedAt, true},
		{"draft stays with the agent", state.PullRequestRecord{Revision: "r1", Draft: true, Merge: contracts.MergeStateClean, Checks: contracts.ChecksPassed}, reviewersAt("r1"), false},
		{"blocked waits on checks or reviews", state.PullRequestRecord{Revision: "r1", Merge: contracts.MergeStateBlocked}, reviewersAt("r1"), false},
		{"conflicting waits on the agent", state.PullRequestRecord{Revision: "r1", Merge: contracts.MergeStateConflicting}, reviewersAt("r1"), false},
		{"clean with a failed check waits on the agent", state.PullRequestRecord{Revision: "r1", Merge: contracts.MergeStateClean, Checks: contracts.ChecksFailed}, reviewersAt("r1"), false},
		{"clean with a pending check waits", state.PullRequestRecord{Revision: "r1", Merge: contracts.MergeStateClean, Checks: contracts.ChecksPending}, reviewersAt("r1"), false},
		{"clean with an action-required check waits", state.PullRequestRecord{Revision: "r1", Merge: contracts.MergeStateClean, Checks: contracts.ChecksActionRequired}, reviewersAt("r1"), false},
		{"clean with unknown checks waits", state.PullRequestRecord{Revision: "r1", Merge: contracts.MergeStateClean, Checks: contracts.ChecksUnknown}, reviewersAt("r1"), false},
		{"clean without any check is ready", state.PullRequestRecord{Revision: "r1", Merge: contracts.MergeStateClean, Checks: contracts.ChecksNone}, approvedAt, true},
		{"a changes request from a reviewer hands it back to the agent", ready, reviewersAt("r1", reviewerIn("ana", contracts.ReviewerChangesRequested)), false},
		{"a changes request among approvals still hands it back", ready, reviewersAt("r1", reviewerIn("ana", contracts.ReviewerApproved), reviewerIn("bo", contracts.ReviewerChangesRequested)), false},
		{"approvals, comments and pending reviews keep it ready", ready, reviewersAt("r1", reviewerIn("ana", contracts.ReviewerApproved), reviewerIn("bo", contracts.ReviewerCommented), reviewerIn("cy", contracts.ReviewerPending)), true},
		{"a clean pull request without any approval waits for the user", ready, reviewersAt("r1"), true},
		{"a stale approval does not make it ready", ready, reviewersAt("r1", state.PullRequestReviewer{Account: "ana", State: contracts.ReviewerApproved, Stale: true}), false},
		{"unknown reviewers do not make it ready", ready, state.PullRequestReviewers{Revision: "r1"}, false},
		{"reviewers read on another revision do not make it ready", ready, reviewersAt("r0"), false},
		{"a review running on the head does not wait for the user", reviewedRecord(ready, verdictRecordedHead, state.AgentReviewRunning), approvedAt, false},
		{"a changes verdict on the head hands it back to the agent", reviewedRecord(ready, verdictRecordedHead, state.AgentReviewChanges), approvedAt, false},
		{"a review of an older head does not hold the pull request", reviewedRecord(ready, "older", state.AgentReviewRunning), approvedAt, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := awaitsUser(tc.record, tc.reviewers); got != tc.want {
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
	if err := os.WriteFile(filepath.Join(dir, "pkg", "a.go"), []byte(strings.Repeat("package pkg\n", 7)), 0o644); err != nil {
		t.Fatal(err)
	}
	reg := prRegistry(t, prState(t, dir, ""), refusingOpener(t))

	out, err := runPR(t, reg, verbPRFile, "--name", "alpha", "--path", "pkg/a.go", "--line", "7", "--json")
	if err != nil {
		t.Fatalf("file: %v", err)
	}
	var view prFileView
	if err = json.Unmarshal([]byte(out), &view); err != nil {
		t.Fatalf("file %q does not decode: %v", out, err)
	}
	if view.Path != "pkg/a.go" || view.Line != 7 || view.Host != state.LocalHost || view.Session != "alpha" {
		t.Fatalf("file view = %+v", view)
	}
	if strings.Contains(out, dir) {
		t.Fatalf("file output %q names the absolute worktree %q", out, dir)
	}
}

func openForLine(t *testing.T, path string) *os.File {
	t.Helper()
	file, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { obs.LogCleanup(file.Close()) })
	return file
}

func TestLineExistsStopsWhenTheContextIsCancelled(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a.go")
	if err := os.WriteFile(path, []byte("one\ntwo\nthree\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := lineExists(ctx, openForLine(t, path), 3); !errors.Is(err, context.Canceled) {
		t.Fatalf("lineExists under a cancelled context = %v, want context.Canceled", err)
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

func TestPRFileRefusesADirectory(t *testing.T) {
	dir := prFixtureRepo(t)
	if err := os.MkdirAll(filepath.Join(dir, "pkg"), 0o755); err != nil {
		t.Fatal(err)
	}
	reg := prRegistry(t, prState(t, dir, ""), refusingOpener(t))

	_, err := runPR(t, reg, verbPRFile, "--name", "alpha", "--path", "pkg", "--json")
	if !errors.Is(err, errSessionPRFileDirectory) {
		t.Fatalf("file on a directory: err = %v, want the directory refusal", err)
	}
}

func TestPRFileReportsAMissingFileApartFromAnOutsidePath(t *testing.T) {
	dir := prFixtureRepo(t)
	reg := prRegistry(t, prState(t, dir, ""), refusingOpener(t))

	_, err := runPR(t, reg, verbPRFile, "--name", "alpha", "--path", "missing.go", "--json")
	if !errors.Is(err, errSessionPRFileMissing) {
		t.Fatalf("file missing.go: err = %v, want the missing-file refusal", err)
	}
	_, err = runPR(t, reg, verbPRFile, "--name", "alpha", "--path", "../missing.go", "--json")
	if !errors.Is(err, errSessionPRFileOutside) {
		t.Fatalf("file ../missing.go: err = %v, want the outside refusal", err)
	}
}

func TestPRFileRefusesALineBeyondTheEndOfTheFile(t *testing.T) {
	dir := prFixtureRepo(t)
	if err := os.WriteFile(filepath.Join(dir, "a.go"), []byte("package a\nfunc a() {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "b.go"), []byte("package b\nfunc b() {}"), 0o644); err != nil {
		t.Fatal(err)
	}
	reg := prRegistry(t, prState(t, dir, ""), refusingOpener(t))

	cases := []struct {
		path, line string
		refused    bool
	}{
		{"a.go", "2", false},
		{"a.go", "3", true},
		{"b.go", "2", false},
		{"b.go", "3", true},
		{"a.go", "1", false},
	}
	for _, tc := range cases {
		_, err := runPR(t, reg, verbPRFile, "--name", "alpha", "--path", tc.path, "--line", tc.line, "--json")
		if refused := err != nil; refused != tc.refused {
			t.Fatalf("file %s line %s: refused = %v (err %v), want %v", tc.path, tc.line, refused, err, tc.refused)
		}
	}
}

func TestLineExistsReadsOnlyUpToTheLine(t *testing.T) {
	path := filepath.Join(t.TempDir(), "long.txt")
	long := strings.Repeat("x", 3*64*1024)
	if err := os.WriteFile(path, []byte(long+"\nsecond\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if ok, err := lineExists(context.Background(), openForLine(t, path), 2); err != nil || !ok {
		t.Fatalf("line 2 across a long line: exists = %v, err = %v", ok, err)
	}
	if ok, err := lineExists(context.Background(), openForLine(t, path), 4); err != nil || ok {
		t.Fatalf("line 4 past the end: exists = %v, err = %v", ok, err)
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
