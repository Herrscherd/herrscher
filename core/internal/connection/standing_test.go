package connection_test

import (
	"errors"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/connection"
)

func TestAPersonHoldsAConnectionAtTheirOwnLevel(t *testing.T) {
	tests := []struct {
		name   string
		person string
		lent   contracts.Level
		want   contracts.Level
		err    error
	}{
		{name: "its owner", person: authz.LocalPersonID, want: contracts.LevelAdmin},
		{name: "a person it is shared with", person: alice, lent: contracts.LevelRead, want: contracts.LevelRead},
		{name: "a person it is not shared with", person: alice, err: connection.ErrNotShared},
		{name: "a person nobody knows", person: "ghost", err: connection.ErrNotShared},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			g := newGate(t)
			if tt.lent != 0 {
				g.lend(tt.person, tt.lent)
			}
			hold, err := connection.NewStanding(g.store, g.clock).Hold(t.Context(), accessWork, tt.person, contracts.LevelSend)
			if !errors.Is(err, tt.err) || hold.Level != tt.want || hold.Still() != (tt.err == nil) {
				t.Fatalf("hold = %+v, %v, want level %v and %v", hold, err, tt.want, tt.err)
			}
			if err := hold.Refund(); err != nil {
				t.Fatalf("refund = %v, want nothing to give back", err)
			}
		})
	}
}

func TestHoldingThroughAShareRecordsItsLastUse(t *testing.T) {
	g := newGate(t)
	g.lend(alice, contracts.LevelSend)
	if _, err := connection.NewStanding(g.store, g.clock).Hold(t.Context(), accessWork, alice, contracts.LevelRead); err != nil {
		t.Fatalf("hold: %v", err)
	}
	if share, shared := g.store.ShareOf(accessWork, alice); !shared || share.LastUsed == nil || !share.LastUsed.Equal(g.now) {
		t.Fatalf("share = %+v, want its last use now", share)
	}
}

func TestAHoldEndsWhenTheLevelOfItsShareChanges(t *testing.T) {
	g := newGate(t)
	g.lend(alice, contracts.LevelSend)
	hold, err := connection.NewStanding(g.store, g.clock).Hold(t.Context(), accessWork, alice, contracts.LevelRead)
	if err != nil {
		t.Fatalf("hold: %v", err)
	}
	g.lend(alice, contracts.LevelRead)
	if hold.Still() {
		t.Fatal("the hold outlives the level it was given at")
	}
}
