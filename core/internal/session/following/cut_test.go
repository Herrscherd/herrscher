package following_test

import (
	"errors"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/session/following"
)

func TestFollowRefusesAGatewayThatIsSwitchedOff(t *testing.T) {
	s := newStage(t, localSession(), func(needs *following.Needs) {
		needs.Cut = func(kind string) bool { return kind == radio }
	})
	_, err := s.desk.Follow(t.Context(), asking(radio, following.Mirror))
	if !errors.Is(err, following.ErrGatewayCut) {
		t.Fatalf("follow by a switched-off gateway = %v, want ErrGatewayCut", err)
	}
	if len(s.salons.openings) != 0 {
		t.Errorf("salons opened on a switched-off gateway = %v, want none", s.salons.openings)
	}
	s.assertGateways(t)
}

func TestAdoptRefusesAGatewayThatIsSwitchedOff(t *testing.T) {
	s := newStage(t, localSession(), func(needs *following.Needs) {
		needs.Cut = func(kind string) bool { return kind == radio }
	})
	_, err := s.desk.Adopt(t.Context(), adopting("salon-1"))
	if !errors.Is(err, following.ErrGatewayCut) {
		t.Fatalf("adopt on a switched-off gateway = %v, want ErrGatewayCut", err)
	}
	s.assertGateways(t)
}

func TestFollowStillOpensASalonOnAGatewayThatIsOn(t *testing.T) {
	s := newStage(t, localSession(), func(needs *following.Needs) {
		needs.Cut = func(kind string) bool { return kind == wireless }
	})
	s.follow(t, radio, following.Mirror)
	if len(s.salons.openings) != 1 {
		t.Errorf("salons opened = %d, want 1", len(s.salons.openings))
	}
}
