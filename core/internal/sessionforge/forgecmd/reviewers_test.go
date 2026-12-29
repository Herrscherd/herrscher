package forgecmd_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	contractsforge "github.com/Herrscherd/herrscher-contracts/forge"
	"github.com/Herrscherd/herrscher/core/internal/forge"
	"github.com/Herrscherd/herrscher/core/internal/forge/forgefake"
	"github.com/Herrscherd/herrscher/core/internal/sessionforge/sessionforgetest"
)

type reviewersForge struct {
	*forgefake.Fake

	reviewers []contractsforge.PullRequestReviewer
	err       error
	calls     int
}

func (f *reviewersForge) PullRequestReviewers(_ context.Context, _ contractsforge.PullRequestRef) ([]contractsforge.PullRequestReviewer, error) {
	f.calls++
	return f.reviewers, f.err
}

type commitsForge struct {
	*forgefake.Fake

	pages [][]contractsforge.PullRequestCommit
	err   error
	seen  []contractsforge.PageRequest
}

func (f *commitsForge) PullRequestCommits(_ context.Context, _ contractsforge.PullRequestRef, page contractsforge.PageRequest) (contractsforge.Page[contractsforge.PullRequestCommit], error) {
	f.seen = append(f.seen, page)
	if f.err != nil {
		return contractsforge.Page[contractsforge.PullRequestCommit]{}, f.err
	}
	return forgefake.PageAt(f.pages, page.Cursor), nil
}

func mustReviewer(t *testing.T, account string, reviewerState contractsforge.ReviewerState) contractsforge.PullRequestReviewer {
	t.Helper()
	reviewer, err := contractsforge.NewPullRequestReviewer(account, contractsforge.ReviewerStanding{State: reviewerState})
	if err != nil {
		t.Fatal(err)
	}
	return reviewer
}

func mustStaleApproval(t *testing.T, account string) contractsforge.PullRequestReviewer {
	t.Helper()
	reviewer, err := contractsforge.NewPullRequestReviewer(account, contractsforge.ReviewerStanding{State: contractsforge.ReviewerApproved, Stale: true})
	if err != nil {
		t.Fatal(err)
	}
	return reviewer
}

func mustCommit(t *testing.T, sha, title, author string) contractsforge.PullRequestCommit {
	t.Helper()
	parsed, err := contractsforge.ParseCommitSHA(sha)
	if err != nil {
		t.Fatal(err)
	}
	commit, err := contractsforge.NewPullRequestCommit(parsed, title, author, time.Date(2026, 12, 20, 9, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	return commit
}

func TestPRReviewersListsTheForgeReviewersInOrder(t *testing.T) {
	st := sessionforgetest.State(t, sessionforgetest.Clone(t), "")
	if err := st.RecordPullRequest("alpha", forge.PullRequestRecord{Number: 42, State: contracts.PullRequestOpen}); err != nil {
		t.Fatal(err)
	}
	fake := &reviewersForge{
		Fake: &forgefake.Fake{Pull: forgefake.OpenPull(t)},
		reviewers: []contractsforge.PullRequestReviewer{
			mustReviewer(t, "ana", contractsforge.ReviewerApproved),
			mustReviewer(t, "bo", contractsforge.ReviewerChangesRequested),
		},
	}
	reg := prRegistry(t, st, fake)

	out, err := runPR(t, reg, "reviewers", "--name", "alpha", "--json")
	if err != nil {
		t.Fatalf("reviewers: %v", err)
	}
	var view reviewersJSON
	if err := json.Unmarshal([]byte(out), &view); err != nil {
		t.Fatalf("reviewers --json %q does not decode: %v", out, err)
	}
	want := []reviewerJSON{
		{Account: "ana", State: contractsforge.ReviewerApproved.String()},
		{Account: "bo", State: contractsforge.ReviewerChangesRequested.String()},
	}
	if !view.Known || len(view.Reviewers) != len(want) || view.Reviewers[0] != want[0] || view.Reviewers[1] != want[1] {
		t.Fatalf("reviewers = %+v, want known with %+v", view, want)
	}
}

func TestPRReviewersMarksAStaleApprovalInTextAndJSON(t *testing.T) {
	st := sessionforgetest.State(t, sessionforgetest.Clone(t), "")
	if err := st.RecordPullRequest("alpha", forge.PullRequestRecord{Number: 42, State: contracts.PullRequestOpen}); err != nil {
		t.Fatal(err)
	}
	fake := &reviewersForge{
		Fake:      &forgefake.Fake{Pull: forgefake.OpenPull(t)},
		reviewers: []contractsforge.PullRequestReviewer{mustStaleApproval(t, "ana")},
	}
	reg := prRegistry(t, st, fake)

	text, err := runPR(t, reg, "reviewers", "--name", "alpha")
	if err != nil {
		t.Fatalf("reviewers: %v", err)
	}
	if !strings.Contains(text, "ana approved on an older commit, not the head") {
		t.Fatalf("reviewers text = %q, want the stale approval named", text)
	}
	out, err := runPR(t, reg, "reviewers", "--name", "alpha", "--json")
	if err != nil {
		t.Fatalf("reviewers --json: %v", err)
	}
	var view reviewersJSON
	if err := json.Unmarshal([]byte(out), &view); err != nil {
		t.Fatalf("reviewers --json %q does not decode: %v", out, err)
	}
	if len(view.Reviewers) != 1 || !view.Reviewers[0].Stale {
		t.Fatalf("reviewers --json = %+v, want the approval stale", view)
	}
}

func TestPRReviewersSaysUnknownWhenTheForgeDoesNotList(t *testing.T) {
	st := sessionforgetest.State(t, sessionforgetest.Clone(t), "")
	if err := st.RecordPullRequest("alpha", forge.PullRequestRecord{Number: 42, State: contracts.PullRequestOpen}); err != nil {
		t.Fatal(err)
	}
	reg := prRegistry(t, st, &forgefake.Fake{Pull: forgefake.OpenPull(t)})

	out, err := runPR(t, reg, "reviewers", "--name", "alpha", "--json")
	if err != nil {
		t.Fatalf("reviewers: %v", err)
	}
	if strings.TrimSpace(out) != `{"known":false}` {
		t.Fatalf("unknown reviewers --json = %q, want {\"known\":false}", out)
	}
	text, err := runPR(t, reg, "reviewers", "--name", "alpha")
	if err != nil {
		t.Fatalf("reviewers text: %v", err)
	}
	if !strings.Contains(text, "#42") || strings.Contains(text, "no reviewer") {
		t.Fatalf("unknown reviewers text %q must name the pull request as unknown, not as empty", text)
	}
}

func TestPRReviewersFailureShowsNoList(t *testing.T) {
	st := sessionforgetest.State(t, sessionforgetest.Clone(t), "")
	if err := st.RecordPullRequest("alpha", forge.PullRequestRecord{Number: 42, State: contracts.PullRequestOpen}); err != nil {
		t.Fatal(err)
	}
	fake := &reviewersForge{Fake: &forgefake.Fake{Pull: forgefake.OpenPull(t)}, err: errors.New("forge down")}
	reg := prRegistry(t, st, fake)

	out, err := runPR(t, reg, "reviewers", "--name", "alpha")
	if err == nil || out != "" {
		t.Fatalf("reviewers after a forge error = %q, %v; want no output and an error", out, err)
	}
}

func TestPRCommitsPassesThePageAndLimitThrough(t *testing.T) {
	st := sessionforgetest.State(t, sessionforgetest.Clone(t), "")
	if err := st.RecordPullRequest("alpha", forge.PullRequestRecord{Number: 42, State: contracts.PullRequestOpen}); err != nil {
		t.Fatal(err)
	}
	fake := &commitsForge{
		Fake: &forgefake.Fake{Pull: forgefake.OpenPull(t)},
		pages: [][]contractsforge.PullRequestCommit{
			{mustCommit(t, "0123456789abcdef0123456789abcdef01234567", "premier", "ana")},
			{mustCommit(t, "89abcdef0123456789abcdef0123456789abcdef", "second", "bo")},
		},
	}
	reg := prRegistry(t, st, fake)

	out, err := runPR(t, reg, "commits", "--name", "alpha", "--page", "1", "--limit", "1")
	if err != nil {
		t.Fatalf("commits: %v", err)
	}
	if len(fake.seen) != 1 || fake.seen[0].Cursor != "1" || fake.seen[0].Limit != 1 {
		t.Fatalf("forge saw %+v, want one request with cursor 1 and limit 1", fake.seen)
	}
	if !strings.Contains(out, "89abcdef") || strings.Contains(out, "premier") {
		t.Fatalf("commits output %q must list the second page only", out)
	}
}

func TestPRCommitsJSONCarriesTheNextPage(t *testing.T) {
	st := sessionforgetest.State(t, sessionforgetest.Clone(t), "")
	if err := st.RecordPullRequest("alpha", forge.PullRequestRecord{Number: 42, State: contracts.PullRequestOpen}); err != nil {
		t.Fatal(err)
	}
	fake := &commitsForge{
		Fake: &forgefake.Fake{Pull: forgefake.OpenPull(t)},
		pages: [][]contractsforge.PullRequestCommit{
			{mustCommit(t, "0123456789abcdef0123456789abcdef01234567", "premier", "ana")},
			{mustCommit(t, "89abcdef0123456789abcdef0123456789abcdef", "second", "bo")},
		},
	}
	reg := prRegistry(t, st, fake)

	out, err := runPR(t, reg, "commits", "--name", "alpha", "--json", "--limit", "1")
	if err != nil {
		t.Fatalf("commits: %v", err)
	}
	var view commitsJSON
	if err := json.Unmarshal([]byte(out), &view); err != nil {
		t.Fatalf("commits --json %q does not decode: %v", out, err)
	}
	if len(view.Commits) != 1 || view.Commits[0].Title != "premier" || view.Next == "" {
		t.Fatalf("commits = %+v, want the first commit and a next cursor", view)
	}
}

func TestPRCommitsFailureShowsNoPartialList(t *testing.T) {
	st := sessionforgetest.State(t, sessionforgetest.Clone(t), "")
	if err := st.RecordPullRequest("alpha", forge.PullRequestRecord{Number: 42, State: contracts.PullRequestOpen}); err != nil {
		t.Fatal(err)
	}
	fake := &commitsForge{Fake: &forgefake.Fake{Pull: forgefake.OpenPull(t)}, err: errors.New("forge down")}
	reg := prRegistry(t, st, fake)

	out, err := runPR(t, reg, "commits", "--name", "alpha")
	if err == nil || out != "" {
		t.Fatalf("commits after a forge error = %q, %v; want no output and an error", out, err)
	}
}

func TestPRCommitsRefusesANonNumericLimit(t *testing.T) {
	st := sessionforgetest.State(t, sessionforgetest.Clone(t), "")
	if err := st.RecordPullRequest("alpha", forge.PullRequestRecord{Number: 42, State: contracts.PullRequestOpen}); err != nil {
		t.Fatal(err)
	}
	fake := &commitsForge{Fake: &forgefake.Fake{Pull: forgefake.OpenPull(t)}}
	reg := prRegistry(t, st, fake)

	if _, err := runPR(t, reg, "commits", "--name", "alpha", "--limit", "many"); err == nil {
		t.Fatal("commits with limit many succeeded, want an error")
	}
	if len(fake.seen) != 0 {
		t.Fatalf("forge was asked %d times for an invalid limit, want 0", len(fake.seen))
	}
}

func TestPRCommitsSaysUnsupportedWhenTheForgeCannotList(t *testing.T) {
	st := sessionforgetest.State(t, sessionforgetest.Clone(t), "")
	if err := st.RecordPullRequest("alpha", forge.PullRequestRecord{Number: 42, State: contracts.PullRequestOpen}); err != nil {
		t.Fatal(err)
	}
	reg := prRegistry(t, st, &forgefake.Fake{Pull: forgefake.OpenPull(t)})

	if out, err := runPR(t, reg, "commits", "--name", "alpha"); err == nil || out != "" {
		t.Fatalf("commits on a forge without the listing = %q, %v; want an error and no list", out, err)
	}
}
