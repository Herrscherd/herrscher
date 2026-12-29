package host

import (
	"context"
	"errors"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher/core/internal/testsupport/warntest"
)

func requireDeadlineBehindDispatch(t *testing.T, run func() error) {
	t.Helper()
	var err error
	warntest.Await(t, warntest.Background(func() { err = run() }), "the wait for the dispatch lock is unbounded")
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("a command waiting for the dispatch lock = %v, want context.DeadlineExceeded", err)
	}
}

func TestReconcilingDeclaredBoundEndsTheWaitOnDispatchLock(t *testing.T) {
	h := newTestHub(t)
	holdDispatch(t, h)
	requireDeadlineBehindDispatch(t, func() error {
		_, err := h.reconciling(t.Context(), 30*time.Millisecond, func(context.Context) (contracts.Result, error) {
			t.Error("the command ran without the dispatch lock")
			return contracts.Result{}, nil
		})
		return err
	})
}

func TestReconcilingWaitOnDispatchLockEndsWithItsContext(t *testing.T) {
	h := newTestHub(t)
	holdDispatch(t, h)
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Millisecond)
	defer cancel()
	requireDeadlineBehindDispatch(t, func() error {
		_, err := h.reconciling(ctx, 0, func(context.Context) (contracts.Result, error) {
			t.Error("the command ran without the dispatch lock")
			return contracts.Result{}, nil
		})
		return err
	})
}

func TestDispatchOfDeclaredBoundCommandEndsItsWaitOnDispatchLock(t *testing.T) {
	h := newTestHub(t)
	bounded := command.Family(mustName(t, "probe"), contracts.RoleOperator, command.Leaf(mustName(t, "bounded"), contracts.EffectWrite, noopRun).Bound(30*time.Millisecond))
	if err := h.reg.Mount(command.Native(), bounded); err != nil {
		t.Fatal(err)
	}
	holdDispatch(t, h)
	requireDeadlineBehindDispatch(t, func() error {
		_, err := h.dispatchAuthorized(t.Context(), []string{"probe", "bounded"})
		return err
	})
}
