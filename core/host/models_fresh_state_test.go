package host

import (
	"context"
	"errors"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

var errBackendReached = errors.New("backend reached")

func TestTheFirstModelAskedForOnAFreshStateIsListedFirst(t *testing.T) {
	t.Setenv(envModelsDiscover, "")
	t.Setenv(EnvRoutePolicy, "")
	t.Setenv("HERRSCHER_BACKEND", "")
	model := nativeModel("a-1")
	model.Efforts = []string{"high"}
	served := servingPlugin("alpha", model)
	served.Backend = func(context.Context, contracts.PluginConfig) (contracts.Backend, error) {
		return nil, errBackendReached
	}
	registerPlugins(t, []contracts.Plugin{served})
	checks := map[string]struct {
		check func(context.Context, *ModelDiscovery) error
		want  error
	}{
		"model": {check: func(ctx context.Context, models *ModelDiscovery) error {
			return validateModelChoice(ctx, models, "alpha", model.ID)
		}},
		"owner": {check: func(ctx context.Context, models *ModelDiscovery) error {
			_, err := modelVendor(ctx, models, model.ID)
			return err
		}},
		"effort": {check: func(ctx context.Context, models *ModelDiscovery) error {
			return validateEffortChoice(ctx, models, "", model.ID, "high")
		}},
		"launch": {check: func(ctx context.Context, models *ModelDiscovery) error {
			_, err := launchListedVendor(ctx, models, "", model.ID, "")
			return err
		}},
		"seed": {check: func(ctx context.Context, models *ModelDiscovery) error {
			_, err := seedKind(ctx, models, state.Session{ModelID: model.ID})
			return err
		}},
		"backend": {check: func(ctx context.Context, models *ModelDiscovery) error {
			_, err := BuildBackendFor(ctx, clitext.NewMessages(), BackendRequest{ModelID: model.ID, Models: models})
			return err
		}, want: errBackendReached},
	}
	for name, test := range checks {
		t.Run(name, func(t *testing.T) {
			models := newModelDiscovery(clitext.NewMessages(), filepath.Join(t.TempDir(), "state.json"))
			if err := test.check(t.Context(), models); !errors.Is(err, test.want) {
				t.Fatalf("error = %v, want %v", err, test.want)
			}
		})
	}
}

func TestAFailedListingIsSharedThenRetried(t *testing.T) {
	t.Setenv(envModelsDiscover, "")
	statePath := filepath.Join(t.TempDir(), "state.json")
	synctest.Test(t, func(t *testing.T) {
		var asked atomic.Int32
		plugins := discoveringPlugins(func(context.Context, contracts.DiscoveryAccess) ([]contracts.ModelSpec, error) {
			asked.Add(1)
			return nil, errModelsOffline
		})
		models := newModelDiscovery(clitext.NewMessages(), statePath)
		var callers sync.WaitGroup
		for range 3 {
			callers.Go(func() { models.ensureListedFor(t.Context(), plugins, "a-1") })
		}
		callers.Wait()
		if got := asked.Load(); got != 1 {
			t.Fatalf("backend asked %d times by three callers, want once", got)
		}
		time.Sleep(unlistedRetryAfter)
		models.ensureListedFor(t.Context(), plugins, "a-1")
		if got := asked.Load(); got != 2 {
			t.Fatalf("backend asked %d times after the retry delay, want twice", got)
		}
	})
}

func TestACanceledListingDoesNotDelayTheNextOne(t *testing.T) {
	t.Setenv(envModelsDiscover, "")
	plugins := discoveringPlugins(func(ctx context.Context, _ contracts.DiscoveryAccess) ([]contracts.ModelSpec, error) {
		return []contracts.ModelSpec{nativeModel("a-1")}, ctx.Err()
	})
	models := newModelDiscovery(clitext.NewMessages(), filepath.Join(t.TempDir(), "state.json"))
	canceled, cancel := context.WithCancel(t.Context())
	cancel()
	models.ensureListedFor(canceled, plugins, "a-1")
	models.ensureListedFor(t.Context(), plugins, "a-1")
	if got := offeredIDs(models, plugins); len(got) != 1 {
		t.Fatalf("models after a canceled listing = %v, want a-1", got)
	}
}

func TestACanceledCallerDoesNotWaitForTheListing(t *testing.T) {
	t.Setenv(envModelsDiscover, "")
	statePath := filepath.Join(t.TempDir(), "state.json")
	synctest.Test(t, func(t *testing.T) {
		answer := make(chan struct{})
		plugins := discoveringPlugins(func(context.Context, contracts.DiscoveryAccess) ([]contracts.ModelSpec, error) {
			<-answer
			return []contracts.ModelSpec{nativeModel("a-1")}, nil
		})
		models := newModelDiscovery(clitext.NewMessages(), statePath)
		var callers sync.WaitGroup
		callers.Go(func() { models.ensureListedFor(t.Context(), plugins, "a-1") })
		synctest.Wait()
		canceled, cancel := context.WithCancel(t.Context())
		cancel()
		asked := time.Now()
		models.ensureListedFor(canceled, plugins, "a-1")
		waited := time.Since(asked)
		close(answer)
		callers.Wait()
		if waited != 0 {
			t.Fatalf("canceled caller waited %s for the listing", waited)
		}
	})
}
