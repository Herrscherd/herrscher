package host

import (
	"testing"
	"time"
)

func TestAnApprovalAnswerIsNotHeldBehindALongCommand(t *testing.T) {
	h := answerHub(t, nil, nil)
	if err := h.dispatchMu.LockContext(t.Context()); err != nil {
		t.Fatal(err)
	}
	defer h.dispatchMu.Unlock()
	done := make(chan error, 1)
	go func() {
		_, err := h.dispatchAuthorized(t.Context(), []string{nsApprove, verbAllow, "abc"})
		done <- err
	}()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("approve allow of an unknown approval was answered")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("approve allow waited behind a long command that holds the dispatch lock")
	}
}

func TestApproveListWaitsForTheDispatchLockLikeEveryReconciledVerb(t *testing.T) {
	h := answerHub(t, nil, nil)
	if err := h.dispatchMu.LockContext(t.Context()); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		_, err := h.dispatchAuthorized(t.Context(), []string{nsApprove, "list"})
		done <- err
	}()
	select {
	case err := <-done:
		h.dispatchMu.Unlock()
		t.Fatalf("approve list ran while a long command held the dispatch lock (err %v)", err)
	case <-time.After(300 * time.Millisecond):
	}
	h.dispatchMu.Unlock()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("approve list did not run once the dispatch lock was released")
	}
}

func TestTheApproveAskBoundIsTheHookWait(t *testing.T) {
	h := answerHub(t, nil, nil)
	got := declaredBoundOf(h.reg.Index(), []string{nsApprove, "ask", "--session", "s1", "--tool", "Bash"})
	if got == 0 || got != approveAskBound() || got != HookAnswerWait() {
		t.Fatalf("approve ask bound = %v, want the hook wait %v", got, HookAnswerWait())
	}
}
