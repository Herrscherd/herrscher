package gateways

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/plugin"
)

type namedGateway struct {
	fakeGateway

	owner string
}

func ownedGateway(kind, owner string, failures int) plugin.Plugin {
	calls := 0
	return plugin.Plugin{
		Manifest: contracts.Manifest{Kind: kind, Category: contracts.CategoryGateway},
		Gateway: func(context.Context, contracts.PluginConfig) (plugin.GatewaySet, error) {
			calls++
			if calls <= failures {
				return plugin.GatewaySet{}, errors.New("temporary failure in name resolution")
			}
			return plugin.GatewaySet{Gateway: namedGateway{owner: owner}}, nil
		},
	}
}

func builtOwner(t *testing.T, hub *Hub, kind string) string {
	t.Helper()
	set, _ := hub.Get(kind)
	built, ok := set.Gateway.(namedGateway)
	if !ok {
		t.Fatalf("the gateway of kind %q is %T, want a declared one", kind, set.Gateway)
	}
	return built.owner
}

func TestTwoGatewaysDeclaringOneKindKeepTheFirstDeclaredWhicheverMountsFirst(t *testing.T) {
	orders := []struct {
		name                  string
		firstFailures, second int
	}{
		{name: "both mount at boot", firstFailures: 0, second: 0},
		{name: "the first declared mounts at boot and the second is offered to Retry", firstFailures: 0, second: 1},
		{name: "the first declared joins through Retry after the second mounted", firstFailures: 1, second: 0},
	}
	for _, order := range orders {
		t.Run(order.name, func(t *testing.T) {
			hub, err := Build(context.Background(), []plugin.Plugin{
				ownedGateway("alpha", "first", order.firstFailures),
				ownedGateway("alpha", "second", order.second),
				gw("beta", false),
			}, func(string) string { return "" })
			if err != nil {
				t.Fatalf("Build: %v", err)
			}
			fastRetries(hub)
			hub.AwaitPending(context.Background(), time.Second, nil)
			if got := hub.Kinds(); !slices.Equal(got, []string{"alpha", "beta"}) {
				t.Errorf("Kinds() = %v, want each kind once", got)
			}
			if got := builtOwner(t, hub, "alpha"); got != "first" {
				t.Fatalf("the kind is held by %q, want the first declared gateway", got)
			}
		})
	}
}

func TestASecondGatewayDeclaringAKindAlreadyDeclaredIsReportedNotBuilt(t *testing.T) {
	hub, err := Build(context.Background(), []plugin.Plugin{
		ownedGateway("alpha", "first", 0),
		ownedGateway("alpha", "second", 0),
	}, func(string) string { return "" })
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	if refused := hub.Refused(); len(refused) != 1 || refused[0] != "alpha" {
		t.Fatalf("Refused() = %v, want the duplicate kind alpha", refused)
	}
	if failures := hub.Failures(); len(failures) != 0 {
		t.Fatalf("Failures() = %v, want none: a refused duplicate is not a failed build", failures)
	}
	if hub.Pending() {
		t.Fatal("a refused duplicate must not be left pending for Retry")
	}
}

func TestKindsFollowDeclarationOrderNotMountOrder(t *testing.T) {
	hub, err := Build(context.Background(), []plugin.Plugin{
		ownedGateway("alpha", "first", 1),
		ownedGateway("beta", "second", 0),
	}, func(string) string { return "" })
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	if got := hub.Kinds(); len(got) != 1 || got[0] != "beta" {
		t.Fatalf("Kinds() before Retry = %v, want [beta]", got)
	}
	fastRetries(hub)
	hub.AwaitPending(context.Background(), time.Second, nil)
	if got := hub.Kinds(); len(got) != 2 || got[0] != "alpha" || got[1] != "beta" {
		t.Fatalf("Kinds() = %v, want the declaration order [alpha beta]", got)
	}
}
