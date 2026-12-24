package host

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/forge/forgefake"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/internal/forge"
)

type reviewersForge struct {
	*forgefake.Fake

	reviewers []contracts.PullRequestReviewer
	err       error
	calls     int
}

func (f *reviewersForge) PullRequestReviewers(_ context.Context, _ contracts.PullRequestRef) ([]contracts.PullRequestReviewer, error) {
	f.calls++
	return f.reviewers, f.err
}

type commitsForge struct {
	*forgefake.Fake

	pages [][]contracts.PullRequestCommit
	err   error
	seen  []contracts.PageRequest
}

func (f *commitsForge) PullRequestCommits(_ context.Context, _ contracts.PullRequestRef, page contracts.PageRequest) (contracts.Page[contracts.PullRequestCommit], error) {
	f.seen = append(f.seen, page)
	if f.err != nil {
		return contracts.Page[contracts.PullRequestCommit]{}, f.err
	}
	return forgefake.PageAt(f.pages, page.Cursor), nil
}

func mustReviewer(t *testing.T, account string, reviewerState contracts.ReviewerState) contracts.PullRequestReviewer {
	t.Helper()
	reviewer, err := contracts.NewPullRequestReviewer(account, contracts.ReviewerStanding{State: reviewerState})
	if err != nil {
		t.Fatal(err)
	}
	return reviewer
}

func mustStaleApproval(t *testing.T, account string) contracts.PullRequestReviewer {
	t.Helper()
	reviewer, err := contracts.NewPullRequestReviewer(account, contracts.ReviewerStanding{State: contracts.ReviewerApproved, Stale: true})
	if err != nil {
		t.Fatal(err)
	}
	return reviewer
}

func mustCommit(t *testing.T, sha, title, author string) contracts.PullRequestCommit {
	t.Helper()
	parsed, err := contracts.ParseCommitSHA(sha)
	if err != nil {
		t.Fatal(err)
	}
	commit, err := contracts.NewPullRequestCommit(parsed, title, author, time.Date(2026, 12, 20, 9, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	return commit
}

func TestPRReviewersListsTheForgeReviewersInOrder(t *testing.T) {
	st := prState(t, prFixtureRepo(t), "")
	if err := st.RecordPullRequest("alpha", forge.PullRequestRecord{Number: 42, State: contracts.PullRequestOpen}); err != nil {
		t.Fatal(err)
	}
	fake := &reviewersForge{
		Fake: &forgefake.Fake{Pull: forgefake.OpenPull(t)},
		reviewers: []contracts.PullRequestReviewer{
			mustReviewer(t, "ana", contracts.ReviewerApproved),
			mustReviewer(t, "bo", contracts.ReviewerChangesRequested),
		},
	}
	reg := prRegistry(t, st, prForgeOpener(fake))

	out, err := runPR(t, reg, verbPRReviewers, "--name", "alpha", "--json")
	if err != nil {
		t.Fatalf("reviewers: %v", err)
	}
	var view prReviewersView
	if err := json.Unmarshal([]byte(out), &view); err != nil {
		t.Fatalf("reviewers --json %q does not decode: %v", out, err)
	}
	want := []prReviewerView{
		{Account: "ana", State: contracts.ReviewerApproved.String()},
		{Account: "bo", State: contracts.ReviewerChangesRequested.String()},
	}
	if !view.Known || len(view.Reviewers) != len(want) || view.Reviewers[0] != want[0] || view.Reviewers[1] != want[1] {
		t.Fatalf("reviewers = %+v, want known with %+v", view, want)
	}
}

func TestPRReviewersMarksAStaleApprovalInTextAndJSON(t *testing.T) {
	st := prState(t, prFixtureRepo(t), "")
	if err := st.RecordPullRequest("alpha", forge.PullRequestRecord{Number: 42, State: contracts.PullRequestOpen}); err != nil {
		t.Fatal(err)
	}
	fake := &reviewersForge{
		Fake:      &forgefake.Fake{Pull: forgefake.OpenPull(t)},
		reviewers: []contracts.PullRequestReviewer{mustStaleApproval(t, "ana")},
	}
	reg := prRegistry(t, st, prForgeOpener(fake))

	text, err := runPR(t, reg, verbPRReviewers, "--name", "alpha")
	if err != nil {
		t.Fatalf("reviewers: %v", err)
	}
	if !strings.Contains(text, "ana approved on an older commit, not the head") {
		t.Fatalf("reviewers text = %q, want the stale approval named", text)
	}
	out, err := runPR(t, reg, verbPRReviewers, "--name", "alpha", "--json")
	if err != nil {
		t.Fatalf("reviewers --json: %v", err)
	}
	var view prReviewersView
	if err := json.Unmarshal([]byte(out), &view); err != nil {
		t.Fatalf("reviewers --json %q does not decode: %v", out, err)
	}
	if len(view.Reviewers) != 1 || !view.Reviewers[0].Stale {
		t.Fatalf("reviewers --json = %+v, want the approval stale", view)
	}
}

func TestPRReviewersSaysUnknownWhenTheForgeDoesNotList(t *testing.T) {
	st := prState(t, prFixtureRepo(t), "")
	if err := st.RecordPullRequest("alpha", forge.PullRequestRecord{Number: 42, State: contracts.PullRequestOpen}); err != nil {
		t.Fatal(err)
	}
	reg := prRegistry(t, st, prForgeOpener(&forgefake.Fake{Pull: forgefake.OpenPull(t)}))

	out, err := runPR(t, reg, verbPRReviewers, "--name", "alpha", "--json")
	if err != nil {
		t.Fatalf("reviewers: %v", err)
	}
	if strings.TrimSpace(out) != `{"known":false}` {
		t.Fatalf("unknown reviewers --json = %q, want {\"known\":false}", out)
	}
	text, err := runPR(t, reg, verbPRReviewers, "--name", "alpha")
	if err != nil {
		t.Fatalf("reviewers text: %v", err)
	}
	if !strings.Contains(text, "#42") || strings.Contains(text, "no reviewer") {
		t.Fatalf("unknown reviewers text %q must name the pull request as unknown, not as empty", text)
	}
}

func TestPRReviewersFailureShowsNoList(t *testing.T) {
	st := prState(t, prFixtureRepo(t), "")
	if err := st.RecordPullRequest("alpha", forge.PullRequestRecord{Number: 42, State: contracts.PullRequestOpen}); err != nil {
		t.Fatal(err)
	}
	fake := &reviewersForge{Fake: &forgefake.Fake{Pull: forgefake.OpenPull(t)}, err: errors.New("forge down")}
	reg := prRegistry(t, st, prForgeOpener(fake))

	out, err := runPR(t, reg, verbPRReviewers, "--name", "alpha")
	if err == nil || out != "" {
		t.Fatalf("reviewers after a forge error = %q, %v; want no output and an error", out, err)
	}
}

func TestPRCommitsPassesThePageAndLimitThrough(t *testing.T) {
	st := prState(t, prFixtureRepo(t), "")
	if err := st.RecordPullRequest("alpha", forge.PullRequestRecord{Number: 42, State: contracts.PullRequestOpen}); err != nil {
		t.Fatal(err)
	}
	fake := &commitsForge{
		Fake: &forgefake.Fake{Pull: forgefake.OpenPull(t)},
		pages: [][]contracts.PullRequestCommit{
			{mustCommit(t, "0123456789abcdef0123456789abcdef01234567", "premier", "ana")},
			{mustCommit(t, "89abcdef0123456789abcdef0123456789abcdef", "second", "bo")},
		},
	}
	reg := prRegistry(t, st, prForgeOpener(fake))

	out, err := runPR(t, reg, verbPRCommits, "--name", "alpha", "--page", "1", "--limit", "1")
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
	st := prState(t, prFixtureRepo(t), "")
	if err := st.RecordPullRequest("alpha", forge.PullRequestRecord{Number: 42, State: contracts.PullRequestOpen}); err != nil {
		t.Fatal(err)
	}
	fake := &commitsForge{
		Fake: &forgefake.Fake{Pull: forgefake.OpenPull(t)},
		pages: [][]contracts.PullRequestCommit{
			{mustCommit(t, "0123456789abcdef0123456789abcdef01234567", "premier", "ana")},
			{mustCommit(t, "89abcdef0123456789abcdef0123456789abcdef", "second", "bo")},
		},
	}
	reg := prRegistry(t, st, prForgeOpener(fake))

	out, err := runPR(t, reg, verbPRCommits, "--name", "alpha", "--json", "--limit", "1")
	if err != nil {
		t.Fatalf("commits: %v", err)
	}
	var view prCommitsView
	if err := json.Unmarshal([]byte(out), &view); err != nil {
		t.Fatalf("commits --json %q does not decode: %v", out, err)
	}
	if len(view.Commits) != 1 || view.Commits[0].Title != "premier" || view.Next == "" {
		t.Fatalf("commits = %+v, want the first commit and a next cursor", view)
	}
}

func TestPRCommitsFailureShowsNoPartialList(t *testing.T) {
	st := prState(t, prFixtureRepo(t), "")
	if err := st.RecordPullRequest("alpha", forge.PullRequestRecord{Number: 42, State: contracts.PullRequestOpen}); err != nil {
		t.Fatal(err)
	}
	fake := &commitsForge{Fake: &forgefake.Fake{Pull: forgefake.OpenPull(t)}, err: errors.New("forge down")}
	reg := prRegistry(t, st, prForgeOpener(fake))

	out, err := runPR(t, reg, verbPRCommits, "--name", "alpha")
	if err == nil || out != "" {
		t.Fatalf("commits after a forge error = %q, %v; want no output and an error", out, err)
	}
}

func TestPRCommitsRefusesANonNumericLimit(t *testing.T) {
	st := prState(t, prFixtureRepo(t), "")
	if err := st.RecordPullRequest("alpha", forge.PullRequestRecord{Number: 42, State: contracts.PullRequestOpen}); err != nil {
		t.Fatal(err)
	}
	fake := &commitsForge{Fake: &forgefake.Fake{Pull: forgefake.OpenPull(t)}}
	reg := prRegistry(t, st, prForgeOpener(fake))

	if _, err := runPR(t, reg, verbPRCommits, "--name", "alpha", "--limit", "many"); err == nil {
		t.Fatal("commits with limit many succeeded, want an error")
	}
	if len(fake.seen) != 0 {
		t.Fatalf("forge was asked %d times for an invalid limit, want 0", len(fake.seen))
	}
}

func TestPRCommitsSaysUnsupportedWhenTheForgeCannotList(t *testing.T) {
	st := prState(t, prFixtureRepo(t), "")
	if err := st.RecordPullRequest("alpha", forge.PullRequestRecord{Number: 42, State: contracts.PullRequestOpen}); err != nil {
		t.Fatal(err)
	}
	reg := prRegistry(t, st, prForgeOpener(&forgefake.Fake{Pull: forgefake.OpenPull(t)}))

	if out, err := runPR(t, reg, verbPRCommits, "--name", "alpha"); err == nil || out != "" {
		t.Fatalf("commits on a forge without the listing = %q, %v; want an error and no list", out, err)
	}
}

func TestPRReviewersSnapshotIsReadOnlyForTheSameRevision(t *testing.T) {
	st := prState(t, prFixtureRepo(t), "")
	if err := st.RecordPullRequest("alpha", forge.PullRequestRecord{Number: 42, State: contracts.PullRequestOpen, Revision: "r1"}); err != nil {
		t.Fatal(err)
	}
	if err := st.RecordPullRequestReviewers("alpha", forge.PullRequestReviewers{Revision: "r1", Known: true}); err != nil {
		t.Fatal(err)
	}
	fake := &reviewersForge{Fake: &forgefake.Fake{}}
	pull := forgefake.OpenPull(t)
	pull.Revision = "r1"

	sprs := sessionPRs{store: st, forgeLimit: time.Minute}
	sprs.observeReviewers(t.Context(), fake, pull, "alpha")
	if fake.calls != 0 {
		t.Fatalf("reviewers read %d times for a revision already known, want 0", fake.calls)
	}
}

func TestPRReviewersReadAgainOnANewRevision(t *testing.T) {
	st := prState(t, prFixtureRepo(t), "")
	if err := st.RecordPullRequest("alpha", forge.PullRequestRecord{Number: 42, State: contracts.PullRequestOpen, Revision: "r1"}); err != nil {
		t.Fatal(err)
	}
	if err := st.RecordPullRequestReviewers("alpha", forge.PullRequestReviewers{Revision: "r1", Known: true}); err != nil {
		t.Fatal(err)
	}
	fake := &reviewersForge{Fake: &forgefake.Fake{}, reviewers: []contracts.PullRequestReviewer{mustReviewer(t, "bo", contracts.ReviewerChangesRequested)}}
	pull := forgefake.OpenPull(t)
	pull.Revision = "r2"

	sessionPRs{store: st, forgeLimit: time.Minute}.observeReviewers(t.Context(), fake, pull, "alpha")
	if fake.calls != 1 {
		t.Fatalf("reviewers read %d times for a new revision, want 1", fake.calls)
	}
	sess, _ := st.FindSession("alpha")
	if !sess.PullRequestReviewers.CurrentFor("r2") || !sess.PullRequestReviewers.ChangesRequested() {
		t.Fatalf("stored reviewers = %+v, want known at r2 with a changes request", sess.PullRequestReviewers)
	}
}

func TestPRReviewersFailureIsStoredAsUnknown(t *testing.T) {
	st := prState(t, prFixtureRepo(t), "")
	if err := st.RecordPullRequest("alpha", forge.PullRequestRecord{Number: 42, State: contracts.PullRequestOpen, Revision: "r1"}); err != nil {
		t.Fatal(err)
	}
	fake := &reviewersForge{Fake: &forgefake.Fake{}, err: errors.New("forge down")}
	pull := forgefake.OpenPull(t)
	pull.Revision = "r1"

	sessionPRs{store: st, forgeLimit: time.Minute}.observeReviewers(t.Context(), fake, pull, "alpha")
	sess, _ := st.FindSession("alpha")
	if sess.PullRequestReviewers.Known || sess.PullRequestReviewers.CurrentFor("r1") {
		t.Fatalf("stored reviewers after a failure = %+v, want unknown", sess.PullRequestReviewers)
	}
	if awaitsUser(sess.PullRequestRecord(), sess.PullRequestReviewers) {
		t.Fatal("a pull request whose reviewers failed to read awaits the user, want false")
	}
}

func TestPRReviewersSurviveAPullRequestRefresh(t *testing.T) {
	st := prState(t, prFixtureRepo(t), "")
	if err := st.RecordPullRequest("alpha", forge.PullRequestRecord{Number: 42, State: contracts.PullRequestOpen, Revision: "r1"}); err != nil {
		t.Fatal(err)
	}
	if err := st.RecordPullRequestReviewers("alpha", forge.PullRequestReviewers{Revision: "r1", Known: true, Reviewers: []forge.PullRequestReviewer{{Account: "ana", State: contracts.ReviewerApproved}}}); err != nil {
		t.Fatal(err)
	}
	if err := st.RefreshPullRequest("alpha", forge.PullRequestRecord{Number: 42, State: contracts.PullRequestOpen, Revision: "r1", Draft: true}); err != nil {
		t.Fatal(err)
	}
	sess, _ := st.FindSession("alpha")
	if !sess.PullRequestReviewers.CurrentFor("r1") || len(sess.PullRequestReviewers.Reviewers) != 1 {
		t.Fatalf("reviewers after a refresh = %+v, want the snapshot kept", sess.PullRequestReviewers)
	}
}
