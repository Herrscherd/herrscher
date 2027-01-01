package agenttools

import (
	"slices"
	"testing"

	"github.com/Herrscherd/herrscher/core/envx"
	"github.com/Herrscherd/herrscher/core/gitenv/gitenvtest"
)

func TestSelfToolsEnvDoesNotInheritTheSteeringVariablesOfTheDaemon(t *testing.T) {
	for _, name := range []string{"GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE"} {
		t.Run(name, func(t *testing.T) {
			t.Setenv(name, t.TempDir())
			env := serverEnv("/run/sock")
			if gitenvtest.HasVariable(env, name) {
				t.Fatalf("self-tools environment carries %s of the daemon", name)
			}
			if !slices.Contains(env, envx.CommandSocketVar+"=/run/sock") {
				t.Fatal("self-tools environment lost the session command socket")
			}
		})
	}
}
