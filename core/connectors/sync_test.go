package connectors

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/connectors/connectorstest"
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
