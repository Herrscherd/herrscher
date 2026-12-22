package host

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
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
		"backend": {check: func(ctx context.Context, models *ModelDiscovery) error {
			_, err := BuildBackendFor(ctx, NewMessages(), BackendRequest{ModelID: model.ID, Models: models})
			return err
		}, want: errBackendReached},
	}
	for name, test := range checks {
		t.Run(name, func(t *testing.T) {
			models := newModelDiscovery(newHostMessages(), filepath.Join(t.TempDir(), "state.json"))
			if err := test.check(t.Context(), models); !errors.Is(err, test.want) {
				t.Fatalf("error = %v, want %v", err, test.want)
			}
		})
	}
}
