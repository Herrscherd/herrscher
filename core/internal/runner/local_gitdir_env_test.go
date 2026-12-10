package runner

import (
	"context"
	"testing"

	"github.com/Herrscherd/herrscher/core/gitenv/gitenvtest"
)

func TestLocalCommandEnvDoesNotInheritTheSteeringVariablesOfTheDaemon(t *testing.T) {
	for _, name := range []string{"GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE"} {
		t.Run(name, func(t *testing.T) {
			t.Setenv(name, t.TempDir())
			cmd := Local{}.Command(context.Background(), t.TempDir(), "sh", "-c", "true")
			if gitenvtest.HasVariable(cmd.Env, name) {
				t.Fatalf("local command environment carries %s of the daemon", name)
			}
		})
	}
}
