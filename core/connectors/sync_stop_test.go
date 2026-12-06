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

func TestRemoveGivesUpAtItsBoundWhenASyncIgnoresItsContext(t *testing.T) {
	entered := make(chan struct{}, 1)
	release := make(chan struct{})
	syncDone := make(chan error, 1)
	_, service := stopService(t, func(context.Context, contracts.ConnectorConfig, contracts.ConnectorSecrets) error {
		entered <- struct{}{}
		<-release
		return nil
	})
	service.forgetBound = 100 * time.Millisecond
	t.Cleanup(func() {
		close(release)
		if err := receive(t, syncDone); err != nil {
			t.Errorf("syncInstance = %v", err)
		}
	})
	go func() { syncDone <- service.syncInstance(t.Context(), "gdrive") }()
	receive(t, entered)
	started := time.Now()
	_, err := service.Remove(context.Background(), "gdrive")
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
