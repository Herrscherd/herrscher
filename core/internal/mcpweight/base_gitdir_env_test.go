package mcpweight

import (
	"testing"

	"github.com/Herrscherd/herrscher/core/gitenv/gitenvtest"
)

func TestUnrestrictedBaseEnvDoesNotInheritTheSteeringVariablesOfTheDaemon(t *testing.T) {
	for _, name := range []string{"GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE"} {
		t.Run(name, func(t *testing.T) {
			t.Setenv(name, t.TempDir())
			if gitenvtest.HasVariable(settings{}.base(), name) {
				t.Fatalf("measured MCP environment carries %s of the daemon", name)
			}
		})
	}
}
