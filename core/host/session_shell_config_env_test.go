package host

import (
	"strings"
	"testing"
)

func TestSessionShellEnvCarriesNoGitConfigOverride(t *testing.T) {
	t.Setenv("GIT_CONFIG_COUNT", "1")
	t.Setenv("GIT_CONFIG_KEY_0", "core.probe")
	t.Setenv("GIT_CONFIG_VALUE_0", "probe")
	for _, entry := range sessionShellEnv() {
		if strings.HasPrefix(entry, "GIT_CONFIG_") {
			t.Fatalf("session shell environment carries a git configuration override: %q", entry)
		}
	}
}
