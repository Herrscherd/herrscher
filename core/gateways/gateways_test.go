package gateways

import (
	"context"
	"errors"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

type fakeGateway struct{}

func (fakeGateway) Manifest() contracts.Manifest { return contracts.Manifest{} }
func (fakeGateway) Post(context.Context, contracts.Conversation, string) (contracts.MessageID, error) {
	return "", nil
}

func (fakeGateway) Reply(context.Context, contracts.Conversation, contracts.MessageID, string) (contracts.MessageID, error) {
	return "", nil
}

func (fakeGateway) React(context.Context, contracts.Conversation, contracts.MessageID, string) error {
	return nil
}

func (fakeGateway) Menu(context.Context, contracts.Conversation, contracts.MessageID, string, []contracts.Choice) error {
	return nil
}

func gw(kind string, fail bool) contracts.Plugin {
	return contracts.Plugin{
		Manifest: contracts.Manifest{Kind: kind, Category: contracts.CategoryGateway},
		Gateway: func(context.Context, contracts.PluginConfig) (contracts.GatewaySet, error) {
			if fail {
				return contracts.GatewaySet{}, errors.New("boom")
			}
			return contracts.GatewaySet{Gateway: fakeGateway{}}, nil
		},
	}
}

func TestBuildAll(t *testing.T) {
	hub, err := Build(context.Background(), []contracts.Plugin{gw("chat", false), gw("terminal", false)}, func(string) string { return "" })
	if err != nil {
		t.Fatal(err)
	}
	if got := hub.Kinds(); len(got) != 2 || got[0] != "chat" || got[1] != "terminal" {
		t.Fatalf("Kinds() = %v, want [chat terminal]", got)
	}
	if _, ok := hub.Get("terminal"); !ok {
		t.Error("terminal gateway should be present")
	}
}

func TestBuildToleratesFailure(t *testing.T) {
	hub, err := Build(context.Background(), []contracts.Plugin{gw("chat", true), gw("terminal", false)}, func(string) string { return "" })
	if err != nil {
		t.Fatal(err)
	}
	if got := hub.Kinds(); len(got) != 1 || got[0] != "terminal" {
		t.Fatalf("Kinds() = %v, want [terminal]", got)
	}
}

func TestBuildReportsToleratedFailures(t *testing.T) {
	hub, err := Build(context.Background(), []contracts.Plugin{gw("chat", true), gw("terminal", false)}, func(string) string { return "" })
	if err != nil {
		t.Fatal(err)
	}
	got := hub.Failures()
	if len(got) != 1 || !strings.Contains(got[0], "chat") || !strings.Contains(got[0], "boom") {
		t.Fatalf("Failures() = %v, want one line naming chat and its cause", got)
	}
	clean, err := Build(context.Background(), []contracts.Plugin{gw("terminal", false)}, func(string) string { return "" })
	if err != nil {
		t.Fatal(err)
	}
	if got := clean.Failures(); len(got) != 0 {
		t.Errorf("Failures() = %v, want none when every gateway built", got)
	}
}

func TestBuildAllFailedAggregates(t *testing.T) {
	_, err := Build(context.Background(), []contracts.Plugin{gw("chat", true)}, func(string) string { return "" })
	if err == nil || !strings.Contains(err.Error(), "chat") {
		t.Fatalf("want aggregated error mentioning chat, got %v", err)
	}
}

func TestBuildRejectsNilGatewaySet(t *testing.T) {
	nilSet := contracts.Plugin{
		Manifest: contracts.Manifest{Kind: "empty", Category: contracts.CategoryGateway},
		Gateway: func(context.Context, contracts.PluginConfig) (contracts.GatewaySet, error) {
			return contracts.GatewaySet{}, nil
		},
	}
	if _, err := Build(context.Background(), []contracts.Plugin{nilSet}, func(string) string { return "" }); err == nil {
		t.Fatal("a factory returning a nil Gateway should be skipped and, as the only plugin, fail the build")
	}
}
