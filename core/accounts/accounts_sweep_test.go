package accounts

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/internal/testsupport/stagingtest"
)

func TestSetDefaultSweepsAStaleStagingFileOfTheDefaults(t *testing.T) {
	store := newStore(t)
	name := mustName(t, "perso")
	if _, err := store.Create(backendfixture.Kind, name); err != nil {
		t.Fatalf("Create: %v", err)
	}
	stale := filepath.Join(store.Root, "."+defaultsFileName+".4242570")
	fresh := filepath.Join(store.Root, "."+defaultsFileName+".4242571")
	stagingtest.Plant(t, stale, time.Hour)
	stagingtest.Plant(t, fresh, time.Second)

	if err := store.SetDefault(context.Background(), backendfixture.Kind, name); err != nil {
		t.Fatalf("SetDefault: %v", err)
	}

	stagingtest.Absent(t, stale)
	stagingtest.Present(t, fresh)
}
