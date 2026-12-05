package connectors

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/connectors/connectorstest"
	"github.com/Herrscherd/herrscher/core/internal/oauthflow"
)

var errSyncBoom = errors.New("sync boom")

func syncService(t *testing.T, period time.Duration, instances ...Instance) (*connectorstest.Fake, Service) {
	t.Helper()
	fake := connectorstest.New(t, testFamily)
	if period > 0 {
		fake.DeclareSync(period)
	}
	catalog := Open(filepath.Join(t.TempDir(), "drives"), testFamily)
	for _, instance := range instances {
		if err := catalog.Add(t.Context(), instance, nil, ""); err != nil {
			t.Fatalf("Add: %v", err)
		}
	}
	return fake, NewService(catalog, fake.Connector())
}

func TestSyncAllSkipsConnectorWithoutSync(t *testing.T) {
	fake, service := syncService(t, 0, Instance{Name: testInstance, Kind: connectorstest.KindPlain})
	if err := service.SyncAll(t.Context()); err != nil {
		t.Fatalf("SyncAll: %v", err)
	}
	service.RunSync(t.Context(), func(err error) { t.Fatalf("RunSync reported %v without a sync", err) })
	if synced := fake.Synced(); len(synced) != 0 {
		t.Fatalf("synced %v, want nothing", synced)
	}
}

func TestSyncAllSyncsEveryInstance(t *testing.T) {
	fake, service := syncService(t, time.Minute,
		Instance{Name: testInstance, Kind: connectorstest.KindPlain},
		Instance{Name: "work", Kind: connectorstest.KindPlain},
	)
	if err := service.SyncAll(t.Context()); err != nil {
		t.Fatalf("SyncAll: %v", err)
	}
	synced := fake.Synced()
	slices.Sort(synced)
	if want := []string{"gdrive", "work"}; !slices.Equal(synced, want) {
		t.Fatalf("synced %v, want %v", synced, want)
	}
}

func TestSyncAllJoinsInstanceFailures(t *testing.T) {
	fake, service := syncService(t, time.Minute,
		Instance{Name: testInstance, Kind: connectorstest.KindPlain},
		Instance{Name: "work", Kind: connectorstest.KindPlain},
	)
	fake.FailSync(errSyncBoom)
	err := service.SyncAll(t.Context())
	if !errors.Is(err, errSyncBoom) {
		t.Fatalf("SyncAll = %v, want the sync failure", err)
	}
	for _, name := range []string{testInstance, "work"} {
		if !strings.Contains(err.Error(), name) {
			t.Fatalf("SyncAll = %v, want the failing instance %s named", err, name)
		}
	}
}

func TestRunSyncReportsFailureAndStopsOnCancel(t *testing.T) {
	fake, service := syncService(t, time.Hour, Instance{Name: testInstance, Kind: connectorstest.KindPlain})
	fake.FailSync(errSyncBoom)
	ctx, cancel := context.WithCancel(t.Context())
	var reported []error
	service.RunSync(ctx, func(err error) {
		reported = append(reported, err)
		cancel()
	})
	if len(reported) != 1 || !errors.Is(reported[0], errSyncBoom) {
		t.Fatalf("reported %v, want the one sync failure", reported)
	}
	if synced := fake.Synced(); !slices.Equal(synced, []string{testInstance}) {
		t.Fatalf("synced %v, want one sync at start", synced)
	}
}

func TestASyncRefreshesAnExpiredOAuthToken(t *testing.T) {
	provider := newFakeOAuthProvider(t)
	fake, service, store := oauthServiceSyncing(t, provider, time.Minute)
	if err := service.Catalog().Add(t.Context(), oauthInstance(testInstance), nil, ""); err != nil {
		t.Fatalf("Add: %v", err)
	}
	stale := oauthflow.Tokens{AccessToken: "stale", RefreshToken: oauthRefresh, Expiry: time.Now().Add(-time.Hour)}
	if err := store.Save(t.Context(), service.tokenSlot(testInstance), stale); err != nil {
		t.Fatalf("Save: %v", err)
	}
	if err := service.SyncAll(t.Context()); err != nil {
		t.Fatalf("SyncAll: %v", err)
	}
	if lent := fake.Lent(); len(lent) != 1 || lent[0] == "stale" {
		t.Fatalf("the sync was lent %q, want a refreshed token", lent)
	}
}

func TestASyncOfAnInstanceRemovedWhileItWaitsForItsTurnDoesNothing(t *testing.T) {
	fake, service := syncService(t, time.Hour, Instance{Name: testInstance, Kind: connectorstest.KindPlain})
	gate := service.gates.of(testInstance)
	gate.turn.Lock()
	done := make(chan error, 1)
	listed := Instance{Name: testInstance, Kind: connectorstest.KindPlain}
	go func() { done <- service.syncInstance(t.Context(), listed) }()
	if err := service.catalog.Remove(t.Context(), testInstance); err != nil {
		t.Fatalf("Remove: %v", err)
	}
	gate.turn.Unlock()
	if err := <-done; err != nil {
		t.Fatalf("sync of the removed instance = %v, want nothing", err)
	}
	if synced := fake.Synced(); len(synced) != 0 {
		t.Fatalf("synced %v after its removal, want nothing", synced)
	}
}

func TestRemoveInterruptsTheSyncInFlightAndNothingSyncsAfterIt(t *testing.T) {
	fake, service := syncService(t, time.Hour, Instance{Name: testInstance, Kind: connectorstest.KindPlain})
	started := fake.HoldSync()
	done := make(chan error, 1)
	go func() { done <- service.SyncAll(t.Context()) }()
	<-started
	removed := make(chan error, 1)
	go func() { removed <- service.Remove(t.Context(), testInstance) }()
	select {
	case err := <-removed:
		if err != nil {
			t.Fatalf("Remove: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Remove waited for the sync in flight instead of interrupting it: Remove still blocked 5s after its call")
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("SyncAll interrupted by Remove = %v, want no failure reported", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Remove did not interrupt the sync in flight: SyncAll still runs 5s after Remove returned")
	}
	if err := service.SyncAll(t.Context()); err != nil {
		t.Fatalf("SyncAll after Remove: %v", err)
	}
	if synced := fake.Synced(); len(synced) != 1 {
		t.Fatalf("synced %v, want only the sync Remove interrupted", synced)
	}
}

func TestASyncThatIgnoresItsContextHoldsRunSyncPastItsCancel(t *testing.T) {
	fake, service := syncService(t, time.Hour, Instance{Name: testInstance, Kind: connectorstest.KindPlain})
	started, release := fake.HoldSyncIgnoringContext()
	t.Cleanup(release)
	ctx, cancel := context.WithCancel(t.Context())
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		service.RunSync(ctx, func(err error) { t.Errorf("RunSync reported %v after its cancel", err) })
	}()
	<-started
	cancel()
	select {
	case <-stopped:
		t.Fatal("RunSync returned while its sync ignored the cancel, want it held until the sync returns")
	case <-time.After(200 * time.Millisecond):
	}
	release()
	select {
	case <-stopped:
	case <-time.After(5 * time.Second):
		t.Fatal("RunSync did not return once its sync returned")
	}
}

func TestASyncRacingARemoveWritesNothingOnceTheRemoveReturns(t *testing.T) {
	fake, service := syncService(t, time.Hour, Instance{Name: testInstance, Kind: connectorstest.KindPlain})
	const syncers = 4
	stop := make(chan struct{})
	var group sync.WaitGroup
	for range syncers {
		group.Add(1)
		go func() {
			defer group.Done()
			for {
				select {
				case <-stop:
					return
				default:
				}
				if err := service.SyncAll(t.Context()); err != nil {
					t.Error(err)
					return
				}
			}
		}()
	}
	if err := service.Remove(t.Context(), testInstance); err != nil {
		t.Fatalf("Remove: %v", err)
	}
	atRemove := len(fake.Synced())
	close(stop)
	group.Wait()
	if after := len(fake.Synced()); after != atRemove {
		t.Fatalf("%d syncs ran after Remove returned, want none", after-atRemove)
	}
}
