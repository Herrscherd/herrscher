package supervisor

import (
	"context"
	"testing"
)

func TestLocalBridgeReceivesTheDaemonStatePath(t *testing.T) {
	s := New(context.Background(), Needs{
		Bin:       "herrscher",
		Layout:    testLayout(t),
		StatePath: "/daemon/state.json",
	})

	cmd, err := s.bridgeCommand(context.Background(), Session{Name: "main", ChannelID: "c1", Command: "banyan"})
	if err != nil {
		t.Fatal(err)
	}
	for idx := 0; idx+1 < len(cmd.Args); idx++ {
		if cmd.Args[idx] == "--state" && cmd.Args[idx+1] == "/daemon/state.json" {
			return
		}
	}
	t.Fatalf("bridge args %v lack --state /daemon/state.json", cmd.Args)
}
