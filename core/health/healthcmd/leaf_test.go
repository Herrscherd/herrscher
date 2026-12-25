package healthcmd_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/health"
	"github.com/Herrscherd/herrscher/core/health/healthcmd"

	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/healthcheck"
)

func TestHealthKeepsTheServiceThatFollowsASwitch(t *testing.T) {
	for _, name := range []string{healthcmd.ParamDeep, healthcmd.ParamWatch, healthcmd.ParamQuiet} {
		input, err := healthcmd.Parse(clitext.NewMessages(), []string{"--" + name, "web"})
		if err != nil {
			t.Fatalf("Parse(--%s web): %v", name, err)
		}
		if !input.Bool(name) || !slices.Equal(input.Rest, []string{"web"}) {
			t.Errorf("--%s web = %v, rest %q, want the switch on and the service web", name, input.Args, input.Rest)
		}
	}
}

func dispatch(t *testing.T, check healthcmd.Check, args ...string) (contracts.Result, error) {
	t.Helper()
	leaf, err := healthcmd.Leaf(check)
	if err != nil {
		t.Fatalf("Leaf: %v", err)
	}
	registry := cli.NewRegistry(clitext.NewMessages())
	if err = registry.MountNative(leaf); err != nil {
		t.Fatalf("MountNative: %v", err)
	}
	ctx := authz.WithPrincipal(t.Context(), authz.Principal{ID: authz.LocalPrincipal})
	return registry.Dispatch(ctx, append([]string{healthcmd.Name}, args...))
}

func TestTheSwitchesReachTheCheck(t *testing.T) {
	var asked healthcheck.Request
	check := func(_ context.Context, request healthcheck.Request) (health.Snapshot, error) {
		asked = request
		return health.Snapshot{}, nil
	}
	if _, err := dispatch(t, check, "--"+healthcmd.ParamDeep, "--"+healthcmd.ParamWatch, "--"+healthcmd.ParamOrigin, "git@forge.example.test:octo/one.git"); err != nil {
		t.Fatalf("dispatch: %v", err)
	}
	if want := (healthcheck.Request{Deep: true, Watching: true, Origin: "git@forge.example.test:octo/one.git"}); asked != want {
		t.Fatalf("request = %+v, want %+v", asked, want)
	}
}

func TestACheckThatRefusesFailsTheCommand(t *testing.T) {
	refusal := errors.New("not ready")
	check := func(context.Context, healthcheck.Request) (health.Snapshot, error) { return health.Snapshot{}, refusal }
	if _, err := dispatch(t, check); !errors.Is(err, refusal) {
		t.Fatalf("error = %v, want %v", err, refusal)
	}
}
