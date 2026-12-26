package worktree

import (
	"context"
	"errors"
	"testing"

	"github.com/Herrscherd/herrscher/core/clitext"
)

func TestRemoteCheckoutBranchReadsTheTypedBranchRefusal(t *testing.T) {
	f := &fakeCommander{stdout: `{"refused":"branch_exists"}`}
	r := NewRemote(clitext.NewMessages(), f, "hs", "inst")

	_, err := r.CheckoutBranch(context.Background(), "/srv/work/proj", "s1", "feat", "")
	var refused *RefusedError
	if !errors.As(err, &refused) || refused.Refusal != RefusedBranchExists {
		t.Fatalf("err = %v, want RefusedBranchExists", err)
	}
	if err.Error() != refuse(RefusedBranchExists, "feat").Error() {
		t.Fatalf("remote refusal %q differs from the local one %q", err.Error(), refuse(RefusedBranchExists, "feat").Error())
	}
}

func TestRemoteCheckoutBranchKeepsTheCreatedBranchOfASuccess(t *testing.T) {
	f := &fakeCommander{stdout: `{"path":"/p","base":"main","created":{"branch":"feat","start":"abc123"}}`}
	r := NewRemote(clitext.NewMessages(), f, "hs", "inst")

	checkout, err := r.CheckoutBranch(context.Background(), "/srv/work/proj", "s1", "feat", "")
	if err != nil {
		t.Fatal(err)
	}
	if checkout.Created != (BranchCreation{Branch: "feat", Start: "abc123"}) {
		t.Fatalf("created = %+v, want feat at abc123", checkout.Created)
	}
}
