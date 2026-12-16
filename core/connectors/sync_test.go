package connectors

import (
	"context"
	"errors"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/connectors/connectorstest"
)

const syncPeriod = 5 * time.Millisecond

type syncFunc = func(context.Context, contracts.ConnectorConfig, contracts.ConnectorSecrets) error

func syncService(t *testing.T, run syncFunc, instances ...Instance) Service {
	t.Helper()
	fake := connectorstest.New(t, testFamily)
	fake.SetSync(syncPeriod, run)
	catalog := Open(filepath.Join(t.TempDir(), "drives"), testFamily)
	for _, instance := range instances {
		if err := catalog.Add(t.Context(), instance, map[string]string{"secret": testSecret}, "secret"); err != nil {
			t.Fatalf("Add: %v", err)
		}
	}
	return NewService(catalog, fake.Connector())
}

func runSyncsAsync(ctx context.Context, service Service, warn func(string, error)) <-chan struct{} {
	done := make(chan struct{})
	go func() {
		defer close(done)
		service.RunSyncs(ctx, warn)
	}()
	return done
}

func receive[T any](t *testing.T, values <-chan T) T {
	t.Helper()
	select {
	case value := <-values:
		return value
	case <-time.After(5 * time.Second):
		t.Fatal("nothing arrived in time")
	}
	var zero T
	return zero
}

func waitStopped(t *testing.T, done <-chan struct{}) {
	t.Helper()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("the sync loop did not stop")
	}
}

func instancesGdriveAndBackup() []Instance {
	return []Instance{
		{Name: "gdrive", Kind: connectorstest.KindKeyed},
		{Name: "backup", Kind: connectorstest.KindKeyed},
	}
}

func TestEveryInstanceIsSyncedAtStartAndEachPeriod(t *testing.T) {
	calls := make(chan string, 64)
	service := syncService(t, func(_ context.Context, config contracts.ConnectorConfig, _ contracts.ConnectorSecrets) error {
		select {
		case calls <- config.Instance.String():
		default:
		}
		return nil
	}, instancesGdriveAndBackup()...)
	ctx, stop := context.WithCancel(t.Context())
	done := runSyncsAsync(ctx, service, nil)
	seen := make(map[string]int)
	for seen["gdrive"] < 2 || seen["backup"] < 2 {
		seen[receive(t, calls)]++
	}
	stop()
	waitStopped(t, done)
}

func TestAFailedSyncIsReportedAndTheNextRoundGoesOn(t *testing.T) {
	unreachable := errors.New("the service is unreachable")
	var attempts atomic.Int32
	rounds := make(chan struct{}, 64)
	reports := make(chan error, 8)
	service := syncService(t, func(context.Context, contracts.ConnectorConfig, contracts.ConnectorSecrets) error {
		select {
		case rounds <- struct{}{}:
		default:
		}
		if attempts.Add(1) == 1 {
			return unreachable
		}
		return nil
	}, Instance{Name: "gdrive", Kind: connectorstest.KindKeyed})
	ctx, stop := context.WithCancel(t.Context())
	done := runSyncsAsync(ctx, service, func(_ string, err error) {
		select {
		case reports <- err:
		default:
		}
	})
	if err := receive(t, reports); !errors.Is(err, unreachable) {
		t.Fatalf("reported = %v, want the unreachable failure", err)
	}
	receive(t, rounds)
	receive(t, rounds)
	stop()
	waitStopped(t, done)
}

func TestTheSyncStopsWhenTheHostStops(t *testing.T) {
	var calls atomic.Int32
	started := make(chan struct{}, 1)
	service := syncService(t, func(context.Context, contracts.ConnectorConfig, contracts.ConnectorSecrets) error {
		calls.Add(1)
		select {
		case started <- struct{}{}:
		default:
		}
		return nil
	}, Instance{Name: "gdrive", Kind: connectorstest.KindKeyed})
	ctx, stop := context.WithCancel(t.Context())
	done := runSyncsAsync(ctx, service, nil)
	receive(t, started)
	stop()
	waitStopped(t, done)
	atStop := calls.Load()
	<-time.After(10 * syncPeriod)
	if after := calls.Load(); after != atStop {
		t.Fatalf("sync ran %d more times after the host stopped", after-atStop)
	}
}

func TestNoSyncRunsForAnInstanceAfterItsForget(t *testing.T) {
	entered := make(chan struct{}, 1)
	release := make(chan struct{})
	var mu sync.Mutex
	removed := false
	violated := false
	calls := make(chan string, 64)
	var backups atomic.Int32
	service := syncService(t, func(_ context.Context, config contracts.ConnectorConfig, _ contracts.ConnectorSecrets) error {
		name := config.Instance.String()
		mu.Lock()
		if removed && name == "gdrive" {
			violated = true
		}
		mu.Unlock()
		select {
		case calls <- name:
		default:
		}
		if name == "backup" && backups.Add(1) == 1 {
			entered <- struct{}{}
			<-release
		}
		return nil
	}, Instance{Name: "backup", Kind: connectorstest.KindKeyed}, Instance{Name: "gdrive", Kind: connectorstest.KindKeyed})
	ctx, stop := context.WithCancel(t.Context())
	done := runSyncsAsync(ctx, service, nil)
	receive(t, entered)
	if _, err := service.Remove(ctx, "gdrive"); err != nil {
		t.Fatalf("Remove = %v", err)
	}
	mu.Lock()
	removed = true
	mu.Unlock()
	close(release)
	for seen := 0; seen < 3; {
		if receive(t, calls) == "backup" {
			seen++
		}
	}
	stop()
	waitStopped(t, done)
	mu.Lock()
	defer mu.Unlock()
	if violated {
		t.Fatal("a sync of gdrive ran after its Remove returned")
	}
}

func TestRemoveWaitsForTheSyncOfItsInstanceInFlight(t *testing.T) {
	entered := make(chan struct{}, 1)
	release := make(chan struct{})
	var first atomic.Bool
	var mu sync.Mutex
	removed := false
	violated := false
	service := syncService(t, func(_ context.Context, _ contracts.ConnectorConfig, _ contracts.ConnectorSecrets) error {
		if first.CompareAndSwap(false, true) {
			entered <- struct{}{}
			<-release
			return nil
		}
		mu.Lock()
		if removed {
			violated = true
		}
		mu.Unlock()
		return nil
	}, Instance{Name: "gdrive", Kind: connectorstest.KindKeyed})
	ctx, stop := context.WithCancel(t.Context())
	done := runSyncsAsync(ctx, service, nil)
	receive(t, entered)
	removeDone := make(chan error, 1)
	go func() { _, err := service.Remove(ctx, "gdrive"); removeDone <- err }()
	select {
	case err := <-removeDone:
		t.Fatalf("Remove returned %v while a sync of its instance was in flight", err)
	case <-time.After(50 * time.Millisecond):
	}
	close(release)
	if err := receive(t, removeDone); err != nil {
		t.Fatalf("Remove = %v", err)
	}
	mu.Lock()
	removed = true
	mu.Unlock()
	stop()
	waitStopped(t, done)
	mu.Lock()
	defer mu.Unlock()
	if violated {
		t.Fatal("a sync of gdrive ran after its Remove returned")
	}
}

func TestRemoveGivesUpItsWaitWhenItsContextEnds(t *testing.T) {
	entered := make(chan struct{}, 1)
	release := make(chan struct{})
	var first atomic.Bool
	service := syncService(t, func(_ context.Context, _ contracts.ConnectorConfig, _ contracts.ConnectorSecrets) error {
		if first.CompareAndSwap(false, true) {
			entered <- struct{}{}
			<-release
		}
		return nil
	}, Instance{Name: "gdrive", Kind: connectorstest.KindKeyed})
	ctx, stop := context.WithCancel(t.Context())
	done := runSyncsAsync(ctx, service, nil)
	receive(t, entered)
	removeCtx, cancelRemove := context.WithCancel(t.Context())
	removeDone := make(chan error, 1)
	go func() { _, err := service.Remove(removeCtx, "gdrive"); removeDone <- err }()
	cancelRemove()
	err := receive(t, removeDone)
	busy, ok := errors.AsType[*SyncBusyError](err)
	if !ok {
		t.Fatalf("Remove = %v, want a *SyncBusyError while the sync still holds its instance", err)
	}
	if busy.Name != "gdrive" || !errors.Is(err, context.Canceled) {
		t.Fatalf("Remove = %v, want the busy instance gdrive and the cancellation", err)
	}
	if _, err := service.catalog.Find("gdrive"); err != nil {
		t.Fatalf("the instance was removed although its Remove gave up: %v", err)
	}
	close(release)
	stop()
	waitStopped(t, done)
}

func TestRemoveRefusesAtOnceWhenItsContextIsAlreadyEnded(t *testing.T) {
	for attempt := range 200 {
		ctx, end := context.WithCancel(t.Context())
		end()
		service := syncService(t, func(context.Context, contracts.ConnectorConfig, contracts.ConnectorSecrets) error {
			return nil
		}, Instance{Name: "gdrive", Kind: connectorstest.KindKeyed})
		_, err := service.Remove(ctx, "gdrive")
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("attempt %d: Remove = %v, want the cancellation when its context already ended and no sync runs", attempt, err)
		}
		if _, busy := errors.AsType[*SyncBusyError](err); busy {
			t.Fatalf("attempt %d: Remove = %v, want no busy sync reported when none runs", attempt, err)
		}
		if _, err := service.catalog.Find("gdrive"); err != nil {
			t.Fatalf("attempt %d: the instance was removed although its context had ended: %v", attempt, err)
		}
	}
}

func TestRemoveReportsTheBusySyncWhenItsContextIsAlreadyEnded(t *testing.T) {
	entered := make(chan struct{}, 1)
	release := make(chan struct{})
	var first atomic.Bool
	service := syncService(t, func(context.Context, contracts.ConnectorConfig, contracts.ConnectorSecrets) error {
		if first.CompareAndSwap(false, true) {
			entered <- struct{}{}
			<-release
		}
		return nil
	}, Instance{Name: "gdrive", Kind: connectorstest.KindKeyed})
	ctx, stop := context.WithCancel(t.Context())
	done := runSyncsAsync(ctx, service, nil)
	receive(t, entered)
	ended, end := context.WithCancel(t.Context())
	end()
	_, err := service.Remove(ended, "gdrive")
	if _, busy := errors.AsType[*SyncBusyError](err); !busy {
		t.Fatalf("Remove = %v, want a *SyncBusyError when its context ended while a sync of it runs", err)
	}
	if _, err := service.catalog.Find("gdrive"); err != nil {
		t.Fatalf("the instance was removed although its context had ended: %v", err)
	}
	close(release)
	stop()
	waitStopped(t, done)
}

func forgetService(t *testing.T, forget func(context.Context, contracts.ConnectorConfig) error) (Service, Catalog) {
	t.Helper()
	connector := contracts.NewConnector[struct{}](testFamily, []contracts.ConnectorKind{{Name: connectorstest.KindKeyed}}, nil).WithHooks(contracts.ConnectorHooks{Forget: forget})
	catalog := Open(filepath.Join(t.TempDir(), "drives"), testFamily)
	if err := catalog.Add(t.Context(), Instance{Name: "gdrive", Kind: connectorstest.KindKeyed}, nil, ""); err != nil {
		t.Fatalf("Add: %v", err)
	}
	return NewService(catalog, connector), catalog
}

func TestRemoveFinishesWhenItsContextEndsAfterTheForgetStarted(t *testing.T) {
	forgotten := make(chan struct{}, 1)
	service, catalog := forgetService(t, func(context.Context, contracts.ConnectorConfig) error {
		forgotten <- struct{}{}
		return nil
	})
	_, unlock, err := catalog.hold(t.Context())
	if err != nil {
		t.Fatalf("lock the catalogue: %v", err)
	}
	removeCtx, cancelRemove := context.WithCancel(t.Context())
	removeDone := make(chan error, 1)
	go func() { _, err := service.Remove(removeCtx, "gdrive"); removeDone <- err }()
	receive(t, forgotten)
	cancelRemove()
	select {
	case err := <-removeDone:
		t.Fatalf("Remove returned %v while the catalogue was still locked after its forget started", err)
	case <-time.After(50 * time.Millisecond):
	}
	unlock()
	if err := receive(t, removeDone); err != nil {
		t.Fatalf("Remove = %v, want it to finish once the catalogue is free", err)
	}
	if _, err := catalog.Find("gdrive"); err == nil {
		t.Fatal("the instance is still listed after its removal finished")
	}
}

func TestRemoveGivesUpAForgetThatFailsAtItsBoundAndAsksToRemoveAgain(t *testing.T) {
	release := make(chan struct{})
	t.Cleanup(func() { close(release) })
	var calls atomic.Int32
	service, catalog := forgetService(t, func(ctx context.Context, _ contracts.ConnectorConfig) error {
		if calls.Add(1) > 1 {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-release:
			return nil
		}
	})
	service.forgetBound = 50 * time.Millisecond
	removeDone := make(chan error, 1)
	go func() { _, err := service.Remove(t.Context(), "gdrive"); removeDone <- err }()
	var err error
	select {
	case err = <-removeDone:
	case <-time.After(2 * time.Second):
		t.Fatal("Remove did not return: its forget holds it past the bound of the removal")
	}
	stalled, ok := errors.AsType[*ForgetStalledError](err)
	if !ok || stalled.Name != "gdrive" {
		t.Fatalf("Remove = %v, want a *ForgetStalledError naming gdrive", err)
	}
	if !errors.Is(err, ErrRemoveAgain) || !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("Remove = %v, want it to ask to remove again and to carry the deadline", err)
	}
	if _, err := catalog.Find("gdrive"); err != nil {
		t.Fatalf("the instance left the catalogue although its forget did not finish: %v", err)
	}
	if _, err := service.Remove(t.Context(), "gdrive"); err != nil {
		t.Fatalf("running remove again: %v", err)
	}
	if _, err := catalog.Find("gdrive"); err == nil {
		t.Fatal("the instance is still listed after the second remove")
	}
}
