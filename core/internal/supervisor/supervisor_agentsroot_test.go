package supervisor

import (
	"context"
	"strings"
	"testing"
)

func TestBridgeArgsIncludesAgentsRootWhenSet(t *testing.T) {
	s := New(context.Background(), Needs{
		Bin:        "herrscher",
		Layout:     testLayout(t),
		AgentsRoot: "/custom/state/agents",
	})
	args := s.bridgeArgs(Session{Name: "main", ChannelID: "c1", Command: "run"})
	if !strings.Contains(strings.Join(args, " "), "--agents-root /custom/state/agents") {
		t.Fatalf("bridgeArgs must pass --agents-root; got %v", args)
	}
}

func TestBridgeArgsOmitsAgentsRootWhenUnset(t *testing.T) {
	s := New(context.Background(), Needs{Bin: "herrscher", Layout: testLayout(t)})
	args := s.bridgeArgs(Session{Name: "main", ChannelID: "c1", Command: "run"})
	if strings.Contains(strings.Join(args, " "), "--agents-root") {
		t.Fatalf("no --agents-root expected when unset; got %v", args)
	}
}
