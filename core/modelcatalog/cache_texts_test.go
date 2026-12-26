package modelcatalog

import (
	"path/filepath"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
)

func TestToCachedKeepsDescriptionAndRole(t *testing.T) {
	cached := toCached([]contracts.ModelSpec{{ID: "a-live", Route: contracts.RouteNative, Description: "acme.model.fast", Role: "acme.role.coder"}})
	if len(cached) != 1 || cached[0].Description != "acme.model.fast" || cached[0].Role != "acme.role.coder" {
		t.Fatalf("toCached dropped the description or the role: %+v", cached)
	}
}

func TestCacheRoundTripsDescriptionAndRole(t *testing.T) {
	path := filepath.Join(t.TempDir(), "models-discovered.json")
	want := cacheWith(time.Now(), cachedModel{ID: "a-live", Label: "A live", Arg: "live", Route: "native", Description: "acme.model.fast", Role: "acme.role.coder"})
	if err := saveDiscoveryCache(clitext.NewMessages(), path, want); err != nil {
		t.Fatalf("saveDiscoveryCache: %v", err)
	}
	got, err := loadDiscoveryCache(clitext.NewMessages(), path)
	if err != nil {
		t.Fatalf("loadDiscoveryCache: %v", err)
	}
	models := got.modelsOf("alpha")
	if len(models) != 1 || models[0].Description != "acme.model.fast" || models[0].Role != "acme.role.coder" {
		t.Fatalf("round trip lost the description or the role: %+v", models)
	}
}
