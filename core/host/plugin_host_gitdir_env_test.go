package host

import (
	"slices"
	"testing"

	"github.com/Herrscherd/herrscher/core/gitenv/gitenvtest"
	"github.com/Herrscherd/herrscher/core/startupsecret"
)

func TestPluginHostCommandDoesNotInheritTheSteeringVariablesOfTheDaemon(t *testing.T) {
	t.Setenv("GIT_DIR", t.TempDir())
	t.Setenv(startupsecret.AnnounceKeyVar, "probe-secret")
	cmd := daemonPluginHost(t)
	if gitenvtest.HasVariable(cmd.Env, "GIT_DIR") {
		t.Fatal("plugin host command carries GIT_DIR of the daemon")
	}
	for _, pair := range startupsecret.AnnounceKey.EnvPairs() {
		if !slices.Contains(cmd.Env, pair) {
			t.Fatalf("plugin host command lost %s", pair)
		}
	}
}
