package issuetrigger

import (
	"context"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

func TestOfferOpensTheSessionOfALabelledIssue(t *testing.T) {
	h := newHarness(t, false)
	h.start()
	issue := h.issue(30, time.Minute, contracts.AssociationMember, "ready")
	if err := h.poller.Offer(context.Background(), h.target, issue, nil); err != nil {
		t.Fatal(err)
	}
	if h.creator.count() != 1 || h.creator.sessions[0].Name != "issue-Herrscherd-herrscher-30" {
		t.Fatalf("sessions = %+v", h.creator.sessions)
	}
}

func TestOfferMatchesAMentionByWholeLogin(t *testing.T) {
	h := newHarness(t, false)
	h.start()
	if err := h.poller.Offer(context.Background(), h.target, h.issue(31, time.Minute, contracts.AssociationCollaborator), []string{"ping @Alice."}); err != nil {
		t.Fatal(err)
	}
	if err := h.poller.Offer(context.Background(), h.target, h.issue(32, time.Minute, contracts.AssociationCollaborator), []string{"ping @alicex"}); err != nil {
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
	if err := h.poller.Offer(context.Background(), h.target, untrusted, nil); err != nil {
		t.Fatal(err)
	}
	pullRequest := h.issue(41, time.Minute, contracts.AssociationMember, "ready")
	pullRequest.IsPullRequest = true
	if err := h.poller.Offer(context.Background(), h.target, pullRequest, nil); err != nil {
		t.Fatal(err)
	}
	if h.creator.count() != 0 {
		t.Fatalf("sessions = %d, want 0", h.creator.count())
	}
}

func TestOfferWithoutAMatchingFilterOpensNothing(t *testing.T) {
	h := newHarness(t, false)
	h.start()
	if err := h.poller.Offer(context.Background(), h.target, h.issue(42, time.Minute, contracts.AssociationMember, "wontfix"), []string{"no mention"}); err != nil {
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
	if err := h.poller.Offer(context.Background(), h.target, issue, nil); err != nil {
		t.Fatal(err)
	}
	if err := h.poller.Offer(context.Background(), h.target, issue, nil); err != nil {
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
