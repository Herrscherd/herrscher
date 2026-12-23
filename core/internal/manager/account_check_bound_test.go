package manager

import (
	"context"
	"errors"
	"testing"
	"time"
)

type stalledHosts struct {
	*fakeHosts
}

func (stalledHosts) CheckAccount(ctx context.Context, _, _, _ string) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(3 * time.Second):
		return errors.New("the check was not bounded")
	}
}

func TestAccountCheckOnAHostStopsAtItsBound(t *testing.T) {
	saved := accountCheckBound
	accountCheckBound = 50 * time.Millisecond
	t.Cleanup(func() { accountCheckBound = saved })

	h := newAccountHandler(t, func(string, string) error { return nil }, nil)
	h.SetHosts(stalledHosts{&fakeHosts{name: "box"}})

	started := time.Now()
	err := h.checkAccountOnHost(context.Background(), "box", runtimeChoice{vendor: "banyan"}, "perso")
	if err == nil {
		t.Fatal("a check that never answers must fail")
	}
	if elapsed := time.Since(started); elapsed > time.Second {
		t.Fatalf("the check took %v, want the bound to stop it", elapsed)
	}
}

func TestAccountCheckWithoutAHostRegistryIsRefusedNotSkipped(t *testing.T) {
	h := newAccountHandler(t, func(string, string) error { return nil }, nil)
	if err := h.checkAccountOnHost(context.Background(), "box", runtimeChoice{vendor: "banyan"}, "perso"); !errors.Is(err, ErrNoHostRegistered) {
		t.Fatalf("err = %v, want ErrNoHostRegistered", err)
	}
}
