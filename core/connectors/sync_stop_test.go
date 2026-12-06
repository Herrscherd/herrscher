package connectors

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/connectors/connectorstest"
)

func stopService(t *testing.T, run syncFunc) (*connectorstest.Fake, Service) {
	t.Helper()
	fake := connectorstest.New(t, testFamily)
	fake.SetSync(syncPeriod, run)
	catalog := Open(filepath.Join(t.TempDir(), "drives"), testFamily)
	if err := catalog.Add(t.Context(), Instance{Name: "gdrive", Kind: connectorstest.KindKeyed}, map[string]string{"secret": testSecret}, "secret"); err != nil {
		t.Fatalf("Add: %v", err)
	}
	return fake, NewService(catalog, fake.Connector())
}

func TestSyncingInstancesNamesASyncInFlight(t *testing.T) {
	entered := make(chan struct{}, 1)
	release := make(chan struct{})
	syncDone := make(chan error, 1)
	_, service := stopService(t, func(context.Context, contracts.ConnectorConfig, contracts.ConnectorSecrets) error {
		entered <- struct{}{}
		<-release
		return nil
	})
	t.Cleanup(func() {
		close(release)
		if err := receive(t, syncDone); err != nil {
			t.Errorf("syncInstance = %v", err)
		}
	})
	go func() { syncDone <- service.syncInstance(t.Context(), "gdrive") }()
	receive(t, entered)
	if got := service.SyncingInstances(); len(got) != 1 || got[0] != "gdrive" {
		t.Fatalf("SyncingInstances = %v, want [gdrive] while its sync runs", got)
	}
}

func TestSyncingInstancesIgnoresARemoveHoldingTheGate(t *testing.T) {
	fake, service := stopService(t, func(context.Context, contracts.ConnectorConfig, contracts.ConnectorSecrets) error {
		return nil
	})
	started, release := fake.HoldForget()
	t.Cleanup(release)
	removeDone := make(chan error, 1)
	go func() { _, err := service.Remove(t.Context(), "gdrive"); removeDone <- err }()
	receive(t, started)
	if got := service.SyncingInstances(); len(got) != 0 {
		t.Fatalf("SyncingInstances = %v while only a Remove holds the instance, want none", got)
	}
	release()
	if err := receive(t, removeDone); err != nil {
		t.Fatalf("Remove = %v", err)
	}
}

const removeReturnGuard = 5 * time.Second

func stuckSync(entered chan<- struct{}, release <-chan struct{}) syncFunc {
	return func(context.Context, contracts.ConnectorConfig, contracts.ConnectorSecrets) error {
		entered <- struct{}{}
		<-release
		return nil
	}
}

func startStuckSync(t *testing.T, service Service, entered <-chan struct{}, release chan struct{}) {
	t.Helper()
	syncDone := make(chan error, 1)
	t.Cleanup(func() {
		close(release)
		if err := receive(t, syncDone); err != nil {
			t.Errorf("syncInstance = %v", err)
		}
	})
	go func() { syncDone <- service.syncInstance(t.Context(), "gdrive") }()
	receive(t, entered)
}

func removeOrFail(ctx context.Context, t *testing.T, service Service) (RevocationOutcome, error) {
	t.Helper()
	type result struct {
		outcome RevocationOutcome
		err     error
	}
	done := make(chan result, 1)
	go func() {
		outcome, err := service.Remove(ctx, "gdrive")
		done <- result{outcome, err}
	}()
	select {
	case got := <-done:
		return got.outcome, got.err
	case <-time.After(removeReturnGuard):
		t.Fatalf("Remove did not return within %v behind a sync that ignores its context", removeReturnGuard)
	}
	return RevocationNotRequired, nil
}

func TestRemoveGivesUpAtItsBoundWhenASyncIgnoresItsContext(t *testing.T) {
	entered := make(chan struct{}, 1)
	release := make(chan struct{})
	_, service := stopService(t, stuckSync(entered, release))
	service.forgetBound = 100 * time.Millisecond
	startStuckSync(t, service, entered, release)
	started := time.Now()
	_, err := removeOrFail(context.Background(), t, service)
	if elapsed := time.Since(started); elapsed > 2*time.Second {
		t.Fatalf("Remove waited %v behind a sync that ignores its context, want it given up at its bound", elapsed)
	}
	if !errors.Is(err, ErrRemoveAgain) {
		t.Fatalf("Remove = %v, want ErrRemoveAgain", err)
	}
	if _, stalled := errors.AsType[*ForgetStalledError](err); !stalled {
		t.Fatalf("Remove = %v, want a ForgetStalledError naming the instance", err)
	}
}

func TestRemoveReturnsTheCancellationOfItsCallerBeforeTheBound(t *testing.T) {
	entered := make(chan struct{}, 1)
	release := make(chan struct{})
	_, service := stopService(t, stuckSync(entered, release))
	service.forgetBound = time.Minute
	startStuckSync(t, service, entered, release)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, err := removeOrFail(ctx, t, service)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("Remove = %v, want the caller's cancellation", err)
	}
	if _, stalled := errors.AsType[*ForgetStalledError](err); stalled {
		t.Fatalf("Remove = %v, a cancellation before the bound must not read as a stalled forget", err)
	}
}

func TestRemoveReturnsTheCancellationWithTheWarningWhenItIsSet(t *testing.T) {
	entered := make(chan struct{}, 1)
	release := make(chan struct{})
	_, service := stopService(t, stuckSync(entered, release))
	service.forgetBound = time.Minute
	if err := service.catalog.Update(t.Context(), "gdrive", func(instance *Instance) error {
		instance.RevocationUnconfirmed = true
		return nil
	}); err != nil {
		t.Fatalf("Update: %v", err)
	}
	startStuckSync(t, service, entered, release)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	outcome, err := removeOrFail(ctx, t, service)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("Remove = %v, want the caller's cancellation", err)
	}
	if outcome != RevocationNotConfirmed {
		t.Fatalf("Remove outcome = %v, want RevocationNotConfirmed so the warning comes back", outcome)
	}
}

func TestRemoveGivesUpAtItsBoundSayingToRevokeWhenTheWarningIsSet(t *testing.T) {
	entered := make(chan struct{}, 1)
	release := make(chan struct{})
	_, service := stopService(t, stuckSync(entered, release))
	service.forgetBound = 100 * time.Millisecond
	if err := service.catalog.Update(t.Context(), "gdrive", func(instance *Instance) error {
		instance.RevocationUnconfirmed = true
		return nil
	}); err != nil {
		t.Fatalf("Update: %v", err)
	}
	startStuckSync(t, service, entered, release)
	outcome, err := removeOrFail(context.Background(), t, service)
	if outcome != RevocationNotConfirmed {
		t.Fatalf("Remove outcome = %v, want RevocationNotConfirmed so the warning comes back", outcome)
	}
	if _, stalled := errors.AsType[*ForgetStalledError](err); !stalled {
		t.Fatalf("Remove = %v, want a ForgetStalledError naming the instance", err)
	}
}
