package accounts

import (
	"testing"

	"github.com/Herrscherd/herrscher/core/gitenv/gitenvtest"
)

func TestStatusEnvDoesNotInheritTheSteeringVariablesOfTheDaemon(t *testing.T) {
	for _, name := range []string{"GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE"} {
		t.Run(name, func(t *testing.T) {
			t.Setenv(name, t.TempDir())
			env := statusEnv("claude", map[string]string{"HERRSCHER_STATUS_PROBE": "1"})
			if gitenvtest.HasVariable(env, name) {
				t.Fatalf("status environment carries %s of the daemon", name)
			}
			if !gitenvtest.HasVariable(env, "HERRSCHER_STATUS_PROBE") {
				t.Fatal("status environment lost the extra variables it was given")
			}
		})
	}
}
