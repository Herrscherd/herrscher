package host

import (
	"context"
	"errors"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

func ownedGateway(kind, owner string, failures int) contracts.Plugin {
	calls := 0
	return contracts.Plugin{
		Manifest: contracts.Manifest{Kind: kind, Category: contracts.CategoryGateway},
		Gateway: func(context.Context, contracts.PluginConfig) (contracts.GatewaySet, error) {
			calls++
			if calls <= failures {
				return contracts.GatewaySet{}, errors.New("temporary failure in name resolution")
			}
			verb := contracts.Cmd{Path: []string{"keyed"}, Params: []contracts.Param{{Name: owner}}}
			return contracts.GatewaySet{Gateway: declaredVerbsGateway{kind: kind, cmds: []contracts.Cmd{verb}}}, nil
		},
	}
}

func contributedOwner(t *testing.T, hub *GatewayHub) string {
	t.Helper()
	var sets []contracts.GatewaySet
	for _, kind := range hub.Kinds() {
		set, _ := hub.Get(kind)
		sets = append(sets, set)
	}
	cmds, err := CollectCommands(sets)
	if err != nil {
		t.Fatalf("CollectCommands: %v", err)
	}
	if len(cmds) != 1 || len(cmds[0].Params) != 1 {
		t.Fatalf("contributed commands = %v, want exactly one keyed verb", cmds)
	}
	return cmds[0].Params[0].Name
}

func TestTwoGatewaysDeclaringOneKindOwnTheVerbsOfTheFirstDeclaredWhicheverMountsFirst(t *testing.T) {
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
			hub, err := BuildHub(context.Background(), []contracts.Plugin{
				ownedGateway("alpha", "first", order.firstFailures),
				ownedGateway("alpha", "second", order.second),
				gw("beta", false),
			}, func(string) string { return "" })
			if err != nil {
				t.Fatalf("BuildHub: %v", err)
			}
			fastRetries(hub)
			hub.AwaitPending(context.Background(), time.Second, nil)
			if got := contributedOwner(t, hub); got != "first" {
				t.Fatalf("the verb owned by %q, want the first declared gateway", got)
			}
		})
	}
}

func TestASecondGatewayDeclaringAKindAlreadyDeclaredIsReportedNotBuilt(t *testing.T) {
	hub, err := BuildHub(context.Background(), []contracts.Plugin{
		ownedGateway("alpha", "first", 0),
		ownedGateway("alpha", "second", 0),
	}, func(string) string { return "" })
	if err != nil {
		t.Fatalf("BuildHub: %v", err)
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
	hub, err := BuildHub(context.Background(), []contracts.Plugin{
		ownedGateway("alpha", "first", 1),
		ownedGateway("beta", "second", 0),
	}, func(string) string { return "" })
	if err != nil {
		t.Fatalf("BuildHub: %v", err)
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
