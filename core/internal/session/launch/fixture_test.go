package launch_test

import (
	"errors"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/internal/session/launch"
	"github.com/Herrscherd/herrscher/core/internal/testsupport/launchtest"
)

const defaultCmd = "banyan"

func twoVendors() *launchtest.World {
	return &launchtest.World{
		Catalogue: map[string]string{
			"gw-banyan-opal-5":   "banyan",
			"gw-banyan-spruce-5": "banyan",
			"gw-banyan-hazel-5":  "banyan",
			"gw-cedar-1":         "cedar",
		},
		Commands: map[string]string{"banyan": "banyan", "cedar": "cedar"},
	}
}

func chooserIn(world *launchtest.World) *launch.Chooser {
	return launch.New(world.Needs(defaultCmd))
}

func choose(t *testing.T, world *launchtest.World, wish launch.Wish) launch.Runtime {
	t.Helper()
	runtime, err := chooserIn(world).Choose(t.Context(), wish)
	if err != nil {
		t.Fatalf("Choose(%+v) = %v", wish, err)
	}
	return runtime
}

func refusedChoice(t *testing.T, world *launchtest.World, wish launch.Wish) error {
	t.Helper()
	runtime, err := chooserIn(world).Choose(t.Context(), wish)
	if err == nil {
		t.Fatalf("Choose(%+v) = %+v, want a refusal", wish, runtime)
	}
	return err
}

func requireDisabled(t *testing.T, err error, vendor string) {
	t.Helper()
	disabled, ok := errors.AsType[*launch.BackendDisabledError](err)
	if !ok || disabled.Vendor != vendor {
		t.Fatalf("err = %v, want %s refused as disabled", err, vendor)
	}
}

func rendered(t *testing.T, notice contracts.Notice) string {
	t.Helper()
	text, err := contracts.NewRenderer().Render(i18n.English, notice)
	if err != nil {
		t.Fatalf("render %s: %v", notice.Code.Key(), err)
	}
	return text
}

func requireNotice(t *testing.T, settled launch.Settlement, code contracts.Code, want string) {
	t.Helper()
	if len(settled.Notices) != 1 || settled.Notices[0].Code != code {
		t.Fatalf("notices = %+v, want one %s", settled.Notices, code.Key())
	}
	if got := rendered(t, settled.Notices[0]); got != want {
		t.Fatalf("notice reads %q, want %q", got, want)
	}
}
