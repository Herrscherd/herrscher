package agentlaunch

import (
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/config"
)

func switchesWithoutEnv(string) string { return "" }

func TestStablePrefixIsOffWithoutFileVariableOrKey(t *testing.T) {
	root := t.TempDir()
	if got := StablePrefix(clitext.NewMessages(), i18n.English, root, "ada", ""); got.On || got.Warning != "" {
		t.Fatalf("AgentStablePrefix with no file and no variable = %+v, want off without a warning", got)
	}
	daemon, ignored := stablePrefixSetting(switchesWithoutEnv, config.Config{})
	if ignored != nil || daemon {
		t.Fatalf("stablePrefixSetting with no variable and no key = %v, %+v; want false, nil", daemon, ignored)
	}
}

func TestContextDeltaIsOffWithoutFileVariableOrKey(t *testing.T) {
	daemon, ignored := contextDeltaSetting(switchesWithoutEnv, config.Config{})
	if ignored != nil || daemon {
		t.Fatalf("contextDeltaSetting with no variable and no key = %v, %+v; want false, nil", daemon, ignored)
	}
}
