package manager

import (
	"slices"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/protocol"

	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestFollowsListEveryBoundGatewayAtItsLevelAndPlace(t *testing.T) {
	session := state.Session{
		Name:            "s1",
		ChannelID:       "main-1",
		Gateways:        []string{"gateway-one", "gateway-two"},
		NotifyLevels:    map[string]string{"gateway-one": "all", "gateway-two": "agreements"},
		Salons:          map[string]string{"gateway-one": "place-1"},
		GatewayOpenedAt: map[string]string{"gateway-one": "2026-12-26T10:00:00Z"},
	}
	want := []protocol.SessionFollow{
		{Gateway: "gateway-one", Place: "place-1", Level: "all", ThreadCreatedAt: "2026-12-26T10:00:00Z"},
		{Gateway: "gateway-two", Place: "main-1", Level: "agreements"},
	}
	if got := followsOf(session); !slices.Equal(got, want) {
		t.Fatalf("follows = %+v, want %+v", got, want)
	}
}

func TestFollowsAreAbsentWhenNoGatewayIsBound(t *testing.T) {
	if got := followsOf(state.Session{Name: "s1"}); got != nil {
		t.Fatalf("follows = %+v, want none", got)
	}
}
