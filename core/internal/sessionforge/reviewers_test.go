package sessionforge_test

import (
	"context"
	"errors"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	contractsforge "github.com/Herrscherd/herrscher-contracts/forge"
	"github.com/Herrscherd/herrscher/core/internal/forge"
	"github.com/Herrscherd/herrscher/core/internal/forge/forgefake"
	"github.com/Herrscherd/herrscher/core/internal/sessionforge"
	"github.com/Herrscherd/herrscher/core/internal/sessionforge/sessionforgetest"
)

type reviewersForge struct {
	*forgefake.Fake

	reviewers []contractsforge.PullRequestReviewer
	err       error
	calls     int
}

func (f *reviewersForge) PullRequestReviewers(context.Context, contractsforge.PullRequestRef) ([]contractsforge.PullRequestReviewer, error) {
	f.calls++
	return f.reviewers, f.err
}

func TestPRReviewersSnapshotIsReadOnlyForTheSameRevision(t *testing.T) {
	st := sessionforgetest.State(t, sessionforgetest.Clone(t), "")
	if err := st.RecordPullRequest("alpha", forge.PullRequestRecord{Number: 42, State: contracts.PullRequestOpen, Revision: "r1"}); err != nil {
		t.Fatal(err)
	}
	if err := st.RecordPullRequestReviewers("alpha", forge.PullRequestReviewers{Revision: "r1", Known: true}); err != nil {
		t.Fatal(err)
	}
	fake := &reviewersForge{Fake: &forgefake.Fake{}}
	pull := forgefake.OpenPull(t)
	pull.Revision = "r1"

	sessionforge.NewDesk(sessionforgetest.Needs(st, fake)).ObserveReviewers(t.Context(), fake, pull, "alpha")
	if fake.calls != 0 {
		t.Fatalf("reviewers read %d times for a revision already known, want 0", fake.calls)
	}
}

func TestPRReviewersReadAgainOnANewRevision(t *testing.T) {
	st := sessionforgetest.State(t, sessionforgetest.Clone(t), "")
	if err := st.RecordPullRequest("alpha", forge.PullRequestRecord{Number: 42, State: contracts.PullRequestOpen, Revision: "r1"}); err != nil {
		t.Fatal(err)
	}
	if err := st.RecordPullRequestReviewers("alpha", forge.PullRequestReviewers{Revision: "r1", Known: true}); err != nil {
		t.Fatal(err)
	}
	reviewer, err := contractsforge.NewPullRequestReviewer("bo", contractsforge.ReviewerStanding{State: contractsforge.ReviewerChangesRequested})
	if err != nil {
		t.Fatal(err)
	}
	fake := &reviewersForge{Fake: &forgefake.Fake{}, reviewers: []contractsforge.PullRequestReviewer{reviewer}}
	pull := forgefake.OpenPull(t)
	pull.Revision = "r2"

	sessionforge.NewDesk(sessionforgetest.Needs(st, fake)).ObserveReviewers(t.Context(), fake, pull, "alpha")
	if fake.calls != 1 {
		t.Fatalf("reviewers read %d times for a new revision, want 1", fake.calls)
	}
	sess, _ := st.FindSession("alpha")
	if !sess.PullRequestReviewers.CurrentFor("r2") || !sess.PullRequestReviewers.ChangesRequested() {
		t.Fatalf("stored reviewers = %+v, want known at r2 with a changes request", sess.PullRequestReviewers)
	}
}

func TestPRReviewersFailureIsStoredAsUnknown(t *testing.T) {
	st := sessionforgetest.State(t, sessionforgetest.Clone(t), "")
	if err := st.RecordPullRequest("alpha", forge.PullRequestRecord{Number: 42, State: contracts.PullRequestOpen, Revision: "r1"}); err != nil {
		t.Fatal(err)
	}
	fake := &reviewersForge{Fake: &forgefake.Fake{}, err: errors.New("forge down")}
	pull := forgefake.OpenPull(t)
	pull.Revision = "r1"

	sessionforge.NewDesk(sessionforgetest.Needs(st, fake)).ObserveReviewers(t.Context(), fake, pull, "alpha")
	sess, _ := st.FindSession("alpha")
	if sess.PullRequestReviewers.Known || sess.PullRequestReviewers.CurrentFor("r1") {
		t.Fatalf("stored reviewers after a failure = %+v, want unknown", sess.PullRequestReviewers)
	}
	if sessionforge.AwaitsUser(sess.PullRequestRecord(), sess.PullRequestReviewers) {
		t.Fatal("a pull request whose reviewers failed to read awaits the user, want false")
	}
}

func TestPRReviewersSurviveAPullRequestRefresh(t *testing.T) {
	st := sessionforgetest.State(t, sessionforgetest.Clone(t), "")
	if err := st.RecordPullRequest("alpha", forge.PullRequestRecord{Number: 42, State: contracts.PullRequestOpen, Revision: "r1"}); err != nil {
		t.Fatal(err)
	}
	if err := st.RecordPullRequestReviewers("alpha", forge.PullRequestReviewers{Revision: "r1", Known: true, Reviewers: []forge.PullRequestReviewer{{Account: "ana", State: contractsforge.ReviewerApproved}}}); err != nil {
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
