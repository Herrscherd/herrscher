package host

import (
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/approval/consent"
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

func TestApproveListDoesNotWaitBehindALongCommand(t *testing.T) {
	h := answerHub(t, nil, nil)
	if err := h.dispatchMu.LockContext(t.Context()); err != nil {
		t.Fatal(err)
	}
	defer h.dispatchMu.Unlock()
	done := make(chan error, 1)
	go func() {
		_, err := h.dispatchAuthorized(t.Context(), []string{nsApprove, "list"})
		done <- err
	}()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("approve list waited behind a long command that holds the dispatch lock")
	}
}

func TestTheApproveAskBoundIsTheDeskBound(t *testing.T) {
	h := answerHub(t, nil, nil)
	got := h.reg.DeclaredBound([]string{nsApprove, "ask", "--session", "s1", "--tool", "Bash"})
	if want := consent.HookBound; got != want {
		t.Fatalf("approve ask bound = %v, want the desk bound %v", got, want)
	}
}
