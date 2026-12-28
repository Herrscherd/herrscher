package supervisor

import (
	"context"
	"strings"
	"testing"
)

func TestBridgeArgsIncludesResume(t *testing.T) {
	s := New(context.Background(), Needs{Bin: "herrscher", Layout: testLayout(t)})
	args := s.bridgeArgs(Session{Name: "main", ChannelID: "c1", Command: "run", ResumeToken: "sid-1"})
	joined := strings.Join(args, " ")
	if !strings.Contains(joined, "--resume sid-1") {
		t.Fatalf("bridgeArgs must pass --resume sid-1; got %q", joined)
	}
}

func TestBridgeArgsOmitsResumeWhenEmpty(t *testing.T) {
	s := New(context.Background(), Needs{Bin: "herrscher", Layout: testLayout(t)})
	args := s.bridgeArgs(Session{Name: "main", ChannelID: "c1", Command: "run"})
	if strings.Contains(strings.Join(args, " "), "--resume") {
		t.Fatalf("no --resume expected for empty token; got %v", args)
	}
}
