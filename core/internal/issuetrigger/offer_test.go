package issuetrigger_test

import (
	"context"
	"errors"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/internal/issuetrigger"
)

func TestOfferOpensTheSessionOfALabelledIssue(t *testing.T) {
	h := newHarness(t, false)
	h.start()
	issue := h.issue(30, time.Minute, contracts.AssociationMember, "ready")
	if err := h.offer(t, issue, nil); err != nil {
		t.Fatal(err)
	}
	if h.creator.count() != 1 || h.creator.sessions[0].Name != "issue-Herrscherd-herrscher-30" {
		t.Fatalf("sessions = %+v", h.creator.sessions)
	}
}

func TestOfferMatchesAMentionByWholeLogin(t *testing.T) {
	h := newHarness(t, false)
	h.start()
	if err := h.offer(t, h.issue(31, time.Minute, contracts.AssociationCollaborator), []string{"ping @Alice."}); err != nil {
		t.Fatal(err)
	}
	if err := h.offer(t, h.issue(32, time.Minute, contracts.AssociationCollaborator), []string{"ping @alicex"}); err != nil {
		t.Fatal(err)
	}
	if h.creator.count() != 1 || h.creator.sessions[0].Name != "issue-Herrscherd-herrscher-31" {
		t.Fatalf("sessions = %+v, want only issue 31", h.creator.sessions)
	}
}

func TestOfferRefusesUntrustedAuthorsAndPullRequests(t *testing.T) {
	h := newHarness(t, false)
	h.start()
	untrusted := h.issue(40, time.Minute, contracts.AssociationNone, "ready")
	if err := h.offer(t, untrusted, nil); err != nil {
		t.Fatal(err)
	}
	pullRequest := h.issue(41, time.Minute, contracts.AssociationMember, "ready")
	pullRequest.IsPullRequest = true
	if err := h.offer(t, pullRequest, nil); err != nil {
		t.Fatal(err)
	}
	if h.creator.count() != 0 {
		t.Fatalf("sessions = %d, want 0", h.creator.count())
	}
}

func TestOfferWithoutAMatchingFilterOpensNothing(t *testing.T) {
	h := newHarness(t, false)
	h.start()
	if err := h.offer(t, h.issue(42, time.Minute, contracts.AssociationMember, "wontfix"), []string{"no mention"}); err != nil {
		t.Fatal(err)
	}
	if h.creator.count() != 0 {
		t.Fatalf("sessions = %d, want 0", h.creator.count())
	}
}

func TestOfferThenPollOpensOneSession(t *testing.T) {
	h := newHarness(t, false)
	h.start()
	issue := h.issue(33, time.Minute, contracts.AssociationMember, "ready")
	if err := h.offer(t, issue, nil); err != nil {
		t.Fatal(err)
	}
	if err := h.offer(t, issue, nil); err != nil {
		t.Fatal(err)
	}
	h.forge.add(issue)
	h.clock = epoch().Add(2 * time.Minute)
	if err := h.poll(t); err != nil {
		t.Fatal(err)
	}
	if h.creator.count() != 1 {
		t.Fatalf("sessions = %d, want 1 after a webhook and a read of the same issue", h.creator.count())
	}
}

func (h *harness) offer(t *testing.T, issue contracts.Issue, texts []string) error {
	t.Helper()
	run, err := h.poller.Offer(h.target.Repo, issue, texts)
	if errors.Is(err, issuetrigger.ErrNotOffered) {
		return nil
	}
	if err != nil {
		return err
	}
	return run(context.Background())
}

func TestOfferReleasesTheClaimWhenTheSessionFails(t *testing.T) {
	h := newHarness(t, false)
	h.start()
	issue := h.issue(50, time.Minute, contracts.AssociationMember, "ready")
	h.creator.failNext = true
	if err := h.offer(t, issue, nil); err == nil {
		t.Fatal("offer must report the failed session")
	}
	if err := h.offer(t, issue, nil); err != nil {
		t.Fatal(err)
	}
	if h.creator.count() != 1 {
		t.Fatalf("sessions = %d, want the issue claimed again after the release", h.creator.count())
	}
}

func TestOfferClaimsSynchronouslyAndOpensLater(t *testing.T) {
	h := newHarness(t, false)
	h.start()
	issue := h.issue(51, time.Minute, contracts.AssociationMember, "ready")
	run, err := h.poller.Offer(h.target.Repo, issue, nil)
	if err != nil || run == nil {
		t.Fatalf("run nil = %t, err = %v", run == nil, err)
	}
	if h.creator.count() != 0 {
		t.Fatal("offer must not create the session before the returned function runs")
	}
	if err := run(context.Background()); err != nil {
		t.Fatal(err)
	}
	if h.creator.count() != 1 {
		t.Fatalf("sessions = %d, want 1", h.creator.count())
	}
}

func TestOfferMentionInAnOlderCommentIsNotSelected(t *testing.T) {
	h := newHarness(t, false)
	h.start()
	issue := h.issue(52, time.Minute, contracts.AssociationCollaborator)
	if err := h.offer(t, issue, []string{"only the new comment, no mention"}); err != nil {
		t.Fatal(err)
	}
	if h.creator.count() != 0 {
		t.Fatalf("sessions = %d, want 0: the filter sees only the texts it is given", h.creator.count())
	}
}
