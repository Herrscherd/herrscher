package supervisor

import (
	"context"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestADormantSessionGetsNoBridge(t *testing.T) {
	s := NewSupervisor(context.Background(), "/bin/herrscher", testLayout(t), nil)
	s.run = func(context.Context, state.Session) { t.Error("a dormant session must not launch its bridge") }

	if err := s.StartWithin(state.Session{Name: "triage", Dormant: true}, 0); err != nil {
		t.Fatal(err)
	}
	if s.Running("triage") {
		t.Fatal("a dormant session is reported running")
	}
}
