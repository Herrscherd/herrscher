package host

import (
	"context"
	"slices"
	"testing"

	"github.com/Herrscherd/herrscher/core/gitenv/gitenvtest"
)

func TestPluginHostCommandDoesNotInheritTheSteeringVariablesOfTheDaemon(t *testing.T) {
	t.Setenv("GIT_DIR", t.TempDir())
	t.Setenv(envAnnounceKey, "probe-secret")
	cmd := pluginHostCommand(context.Background(), "herrscher")
	if gitenvtest.HasVariable(cmd.Env, "GIT_DIR") {
		t.Fatal("plugin host command carries GIT_DIR of the daemon")
	}
	for _, pair := range AnnounceKeyEnvPairs() {
		if !slices.Contains(cmd.Env, pair) {
			t.Fatalf("plugin host command lost %s", pair)
		}
	}
}
