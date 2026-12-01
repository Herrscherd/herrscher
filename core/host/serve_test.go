package host

import (
	"context"
	"path/filepath"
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
	terminal := Deps{Gateway: kindGateway{"terminal"}, Admin: labeledAdmin{"terminal"}}
	gws := []Deps{chat, terminal}

	for _, tc := range []struct {
		homeType string
		want     string
	}{
		{"terminal", "terminal"},
		{"category", "chat"},
		{"forum", "chat"},
	} {
		got, ok := adminForHome(gws, state.HomeRef{ID: "h", Type: tc.homeType}).(labeledAdmin)
		if !ok || got.id != tc.want {
			t.Fatalf("home %q routed to %+v, want admin %q", tc.homeType, got, tc.want)
		}
	}
}

func TestAdminForHomeFallsBackToFirst(t *testing.T) {
	gws := []Deps{{Gateway: kindGateway{"chat"}, Admin: labeledAdmin{"chat"}}}
	got, ok := adminForHome(gws, state.HomeRef{ID: "h", Type: "terminal"}).(labeledAdmin)
	if !ok || got.id != "chat" {
		t.Fatalf("fallback routed to %+v, want admin %q", got, "chat")
	}
}

func TestSeedTerminalHomeWhenForeground(t *testing.T) {
	st := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	seedTerminalHome(st, true)
	if st.Home.Type != "terminal" || st.Home.ID == "" {
		t.Fatalf("home not seeded: %+v", st.Home)
	}
	st2 := state.NewState(filepath.Join(t.TempDir(), "s2.json"))
	logCleanup(st2.SetHome(state.HomeRef{ID: "disc", Type: "category"}))
	seedTerminalHome(st2, true)
	if st2.Home.Type != "category" {
		t.Fatalf("existing home overwritten: %+v", st2.Home)
	}
}
