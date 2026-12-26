package handover

import (
	"errors"
	"fmt"
	"testing"
	"time"
)

func familyWorld() *world {
	child := alpha()
	child.Name = "child"
	w := newWorld(alpha(), child)
	w.roots["child"] = "alpha"
	return w
}

func ownHandover(caller, target string) Order {
	return Order{Caller: caller, Source: caller, Target: target}
}

func TestATreeSharesItsQuotaUntilTheHourIsOver(t *testing.T) {
	w := familyWorld()
	desk := w.desk()
	callers := []string{"alpha", "child", "alpha"}
	for i, caller := range callers {
		if _, err := desk.HandOver(t.Context(), ownHandover(caller, fmt.Sprintf("n%d", i))); err != nil {
			t.Fatalf("handover %d: %v", i+1, err)
		}
	}
	for _, caller := range callers[:2] {
		if _, err := desk.HandOver(t.Context(), ownHandover(caller, "over")); !errors.Is(err, ErrQuota) {
			t.Fatalf("%s past the quota of its tree: err = %v, want ErrQuota", caller, err)
		}
	}
	w.now = w.now.Add(time.Hour)
	if _, err := desk.HandOver(t.Context(), ownHandover("child", "later")); err != nil {
		t.Fatalf("an hour later: %v", err)
	}
}

func TestOnlyAStartedBriefCountsInTheQuota(t *testing.T) {
	w := newWorld(alpha())
	desk := w.desk()
	misplaced := ownHandover("alpha", "beta")
	misplaced.Under = "cat"
	for range perWindow + 1 {
		if _, err := desk.HandOver(t.Context(), misplaced); !errors.Is(err, ErrAgentPlace) {
			t.Fatalf("err = %v, want ErrAgentPlace, which costs nothing", err)
		}
	}
	w.accountErr = errAccount
	for range perWindow + 1 {
		if _, err := desk.HandOver(t.Context(), ownHandover("alpha", "beta")); !errors.Is(err, errAccount) {
			t.Fatalf("err = %v, want the refused account, which costs nothing", err)
		}
	}
	w.accountErr = nil
	w.brief = func(string) (string, error) { return "", errDisk }
	for range perWindow {
		if _, err := desk.HandOver(t.Context(), ownHandover("alpha", "beta")); !errors.Is(err, errDisk) {
			t.Fatalf("err = %v, want the failed brief", err)
		}
	}
	if _, err := desk.HandOver(t.Context(), ownHandover("alpha", "beta")); !errors.Is(err, ErrQuota) {
		t.Fatalf("after %d started briefs: err = %v, want ErrQuota", perWindow, err)
	}
}

func TestATreeHandsOverOnceAtATime(t *testing.T) {
	for _, second := range []string{"alpha", "child"} {
		t.Run(second, func(t *testing.T) {
			started, finish := make(chan struct{}), make(chan struct{})
			w := familyWorld()
			w.brief = func(string) (string, error) {
				close(started)
				<-finish
				return "BRIEF", nil
			}
			desk := w.desk()
			first := make(chan error, 1)
			go func() {
				_, err := desk.HandOver(t.Context(), ownHandover("alpha", "first"))
				first <- err
			}()
			select {
			case <-started:
			case err := <-first:
				t.Fatalf("the first handover ended before its brief: %v", err)
			}
			_, err := desk.HandOver(t.Context(), ownHandover(second, "second"))
			close(finish)
			if !errors.Is(err, ErrBusy) {
				t.Fatalf("a second handover in the same tree: err = %v, want ErrBusy", err)
			}
			if err := <-first; err != nil {
				t.Fatalf("first handover: %v", err)
			}
		})
	}
}

func TestAPersonIsNotBoundedByTheQuota(t *testing.T) {
	w := newWorld(alpha())
	desk := w.desk()
	for i := range perWindow + 2 {
		if _, err := desk.HandOver(t.Context(), Order{Source: "alpha", Target: fmt.Sprintf("n%d", i)}); err != nil {
			t.Fatalf("handover %d: %v", i+1, err)
		}
	}
	if len(w.opened) != perWindow+2 {
		t.Fatalf("opened %d sessions, want %d", len(w.opened), perWindow+2)
	}
}

func TestAnIdleTreeIsForgotten(t *testing.T) {
	now := time.Date(2026, 11, 4, 12, 0, 0, 0, time.UTC)
	quota := newQuota(func() time.Time { return now })
	for _, tree := range []string{"alpha", "beta"} {
		release, err := quota.take(tree)
		if err != nil {
			t.Fatal(err)
		}
		release()
		now = now.Add(window)
	}
	if _, kept := quota.granted["alpha"]; kept {
		t.Fatal("alpha handed nothing over for an hour and is still counted")
	}
}
