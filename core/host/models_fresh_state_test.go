package host

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/backend"
	"github.com/Herrscherd/herrscher-contracts/plugin"
	"github.com/Herrscherd/herrscher/core/agentlaunch"
	"github.com/Herrscherd/herrscher/core/backends"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/modelcatalog"
)

var errBackendReached = errors.New("backend reached")

func TestTheFirstModelAskedForOnAFreshStateIsListedFirst(t *testing.T) {
	t.Setenv(envModelsDiscover, "")
	t.Setenv(modelcatalog.EnvRoutePolicy, "")
	t.Setenv("HERRSCHER_BACKEND", "")
	model := nativeModel("a-1")
	model.Efforts = []string{"high"}
	served := servingPlugin("alpha", model)
	served.Backend = func(context.Context, contracts.PluginConfig) (backend.Backend, error) {
		return nil, errBackendReached
	}
	registerPlugins(t, []plugin.Plugin{served})
	checks := map[string]struct {
		check func(context.Context, *modelcatalog.Discovery) error
		want  error
	}{
		"model": {check: func(ctx context.Context, models *modelcatalog.Discovery) error {
			return models.CheckChoice(ctx, plugin.Default.Backends(), "alpha", model.ID)
		}},
		"owner": {check: func(ctx context.Context, models *modelcatalog.Discovery) error {
			_, err := models.VendorOf(ctx, plugin.Default.Backends(), model.ID)
			return err
		}},
		"effort": {check: func(ctx context.Context, models *modelcatalog.Discovery) error {
			return models.CheckEffort(ctx, plugin.Default.Backends(), "", model.ID, "high")
		}},
		"launch": {check: func(ctx context.Context, models *modelcatalog.Discovery) error {
			_, err := agentlaunch.Installed(models).KindOnceListed(ctx, backends.Wish{Model: model.ID})
			return err
		}},
		"seed": {check: func(ctx context.Context, models *modelcatalog.Discovery) error {
			_, err := agentlaunch.Installed(models).KindIfAny(ctx, agentlaunch.WishOf(&state.Session{ModelID: model.ID}))
			return err
		}},
		"backend": {check: func(ctx context.Context, models *modelcatalog.Discovery) error {
			_, err := agentlaunch.Build(ctx, clitext.NewMessages(), agentlaunch.Request{ModelID: model.ID, Models: models})
			return err
		}, want: errBackendReached},
	}
	for name, test := range checks {
		t.Run(name, func(t *testing.T) {
			models := agentlaunch.ModelDiscoveryAt(clitext.NewMessages(), filepath.Join(t.TempDir(), "state.json"))
			if err := test.check(t.Context(), models); !errors.Is(err, test.want) {
				t.Fatalf("error = %v, want %v", err, test.want)
			}
		})
	}
}
