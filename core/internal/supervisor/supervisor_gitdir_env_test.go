package supervisor

import (
	"context"
	"testing"

	"github.com/Herrscherd/herrscher/core/gitenv/gitenvtest"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestBridgeCommandDoesNotInheritTheSteeringVariablesOfTheDaemon(t *testing.T) {
	for _, name := range []string{"GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE"} {
		t.Run(name, func(t *testing.T) {
			t.Setenv(name, t.TempDir())
			s := NewSupervisor(context.Background(), "herrscher", testLayout(t), nil)
			cmd, err := s.bridgeCommand(context.Background(), state.Session{Name: "main", ChannelID: "c1", Cmd: "banyan"})
			if err != nil {
				t.Fatal(err)
			}
			if gitenvtest.HasVariable(cmd.Env, name) {
				t.Fatalf("bridge child environment carries %s of the daemon", name)
			}
		})
	}
}
