package host

import (
	"context"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

type kindGateway struct{ kind string }

func (g kindGateway) Manifest() contracts.Manifest {
	return contracts.Manifest{Kind: g.kind, Category: contracts.CategoryGateway}
}

func (kindGateway) Post(context.Context, contracts.Conversation, string) (contracts.MessageID, error) {
	return "", nil
}

func (kindGateway) Reply(context.Context, contracts.Conversation, contracts.MessageID, string) (contracts.MessageID, error) {
	return "", nil
}

func (kindGateway) React(context.Context, contracts.Conversation, contracts.MessageID, string) error {
	return nil
}

func (kindGateway) Menu(context.Context, contracts.Conversation, contracts.MessageID, string, []contracts.Choice) error {
	return nil
}

type labeledAdmin struct{ id string }

func (labeledAdmin) Kind(context.Context, string) (string, error)                { return "", nil }
func (labeledAdmin) CreateUnder(context.Context, string, string) (string, error) { return "", nil }
func (labeledAdmin) ForumPost(context.Context, string, string, string) (string, error) {
	return "", nil
}
func (labeledAdmin) Archive(context.Context, string) error      { return nil }
func (labeledAdmin) Send(context.Context, string, string) error { return nil }
func (labeledAdmin) ChannelRef(id string) string                { return id }

func TestAdminForHomeMatchesGatewayKind(t *testing.T) {
	chat := Deps{Gateway: kindGateway{"chat"}, Admin: labeledAdmin{"chat"}}
	gws := []Deps{chat}

	for _, tc := range []struct {
		homeType string
		want     string
	}{
		{"category", "chat"},
		{"forum", "chat"},
	} {
		got, ok := adminForHome(gws, state.HomeRef{ID: "h", Type: tc.homeType}, terminalChannelAdmin{}).(labeledAdmin)
		if !ok || got.id != tc.want {
			t.Fatalf("home %q routed to %+v, want admin %q", tc.homeType, got, tc.want)
		}
	}
}

func TestAdminForHomeFallsBackToFirst(t *testing.T) {
	gws := []Deps{{Gateway: kindGateway{"chat"}, Admin: labeledAdmin{"chat"}}}
	got, ok := adminForHome(gws, state.HomeRef{ID: "h", Type: "category"}, terminalChannelAdmin{}).(labeledAdmin)
	if !ok || got.id != "chat" {
		t.Fatalf("fallback routed to %+v, want admin %q", got, "chat")
	}
}

func TestAdminForTerminalHomeIsHeadless(t *testing.T) {
	gws := []Deps{{Gateway: kindGateway{"chat"}, Admin: labeledAdmin{"chat"}}}
	admin := adminForHome(gws, state.HomeRef{ID: state.HomeTerminal, Type: state.HomeTerminal}, newTerminalChannelAdmin())
	if _, ok := admin.(terminalChannelAdmin); !ok {
		t.Fatalf("terminal home routed to %T, want terminalChannelAdmin", admin)
	}
	if gateway, ok := gatewayForHome(gws, state.HomeRef{ID: state.HomeTerminal, Type: state.HomeTerminal}); ok {
		t.Fatalf("terminal home served by %+v, want no gateway", gateway)
	}
}

func TestAdminForAbsentHomeIsHeadless(t *testing.T) {
	gws := []Deps{{Gateway: kindGateway{"chat"}, Admin: labeledAdmin{"chat"}}}
	admin := adminForHome(gws, state.HomeRef{}, newTerminalChannelAdmin())
	if _, ok := admin.(terminalChannelAdmin); !ok {
		t.Fatalf("absent home routed to %T, want terminalChannelAdmin", admin)
	}
	if gateway, ok := gatewayForHome(gws, state.HomeRef{}); ok {
		t.Fatalf("absent home served by %+v, want no gateway", gateway)
	}
}
