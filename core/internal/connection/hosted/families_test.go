package hosted

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/connectors"
	"github.com/Herrscherd/herrscher/core/connectors/connectorstest"
)

func TestNoFamiliesRunNothing(t *testing.T) {
	var none *Families
	none.RunSyncs(t.Context(), slog.New(slog.DiscardHandler))
	none.RunNotifies(t.Context(), slog.New(slog.DiscardHandler), nil)
	none.WithdrawLeft(t.Context(), nil)
	if _, found := none.Forge(); found || len(none.Names()) != 0 || len(none.Services()) != 0 {
		t.Fatal("no family at all names one")
	}
	if listed, err := none.ForgeConnections(t.Context()); err != nil || len(listed) != 0 {
		t.Fatalf("ForgeConnections = %v, %v, want none", listed, err)
	}
}

func TestTheFamiliesAreListedInTheOrderOfTheirNames(t *testing.T) {
	running := make([]*Family, 0, 3)
	for _, name := range []string{"gamma", "alpha", "beta"} {
		catalog := connectors.Open(t.TempDir(), name)
		running = append(running, NewFamily(Needs{Service: connectors.NewService(catalog, connectorstest.New(t, name).Connector())}))
	}
	families := NewFamilies(running)
	want := []string{"alpha", "beta", "gamma"}
	if names := families.Names(); !slices.Equal(names, want) {
		t.Fatalf("Names() = %v, want %v", names, want)
	}
	services := families.Services()
	for index, name := range want {
		if got := services[index].Connector().Family(); got != name {
			t.Errorf("service %d is the one of %q, want %q", index, got, name)
		}
	}
}

func TestAStopBoundsTheWaitForASyncThatIgnoresItsContext(t *testing.T) {
	fake := connectorstest.New(t, testFamily)
	started := make(chan struct{})
	release := make(chan struct{})
	t.Cleanup(func() { close(release) })
	fake.SetSync(time.Hour, func(context.Context, contracts.ConnectorConfig, contracts.ConnectorSecrets) error {
		close(started)
		<-release
		return nil
	})
	catalog := connectors.Open(t.TempDir(), testFamily)
	if err := catalog.Add(t.Context(), connectors.Instance{Name: "box", Kind: connectorstest.KindPlain}, nil, ""); err != nil {
		t.Fatalf("Add: %v", err)
	}
	families := NewFamilies([]*Family{familyOver(connectors.NewService(catalog, fake.Connector()), nil).Family})
	ctx, cancel := context.WithCancel(t.Context())
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		families.RunSyncs(ctx, slog.New(slog.DiscardHandler))
	}()
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("the sync of box never started: RunSyncs should call it at once")
	}
	cancel()

	stuck := make(chan []error, 1)
	go func() { stuck <- families.AwaitSyncs(stopped, 200*time.Millisecond) }()
	select {
	case errs := <-stuck:
		var stopErr *connectors.SyncStopError
		if len(errs) != 1 || !errors.As(errs[0], &stopErr) || stopErr.Instance != "box" {
			t.Fatalf("stuck syncs = %v, want one SyncStopError naming box", errs)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the stop waited past its bound for a sync that ignores its context")
	}
}

func TestAStopDoesNotWaitOnceTheSyncsReturned(t *testing.T) {
	stopped := make(chan struct{})
	close(stopped)
	if stuck := NewFamilies(nil).AwaitSyncs(stopped, time.Hour); len(stuck) != 0 {
		t.Fatalf("stuck syncs = %v, want none", stuck)
	}
}
