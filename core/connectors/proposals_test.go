package connectors

import (
	"errors"
	"testing"
)

func TestAClaimedProposalCannotBeClaimedTwice(t *testing.T) {
	ledger := newProposalLedger(t.TempDir())
	if err := ledger.add(Proposal{ID: "p1", Operation: "put", Target: "work"}); err != nil {
		t.Fatal(err)
	}
	if _, err := ledger.claim("p1"); err != nil {
		t.Fatalf("first claim: %v", err)
	}
	if _, err := ledger.claim("p1"); !errors.Is(err, ErrProposalBusy) {
		t.Fatalf("second claim = %v, want the proposal busy while it is being decided", err)
	}
	if err := ledger.ignore("p1"); !errors.Is(err, ErrProposalBusy) {
		t.Fatalf("ignore of a claimed proposal = %v, want the proposal busy while it is being decided", err)
	}
	ledger.release("p1")
	if _, err := ledger.claim("p1"); err != nil {
		t.Fatalf("claim after release: %v", err)
	}
}
