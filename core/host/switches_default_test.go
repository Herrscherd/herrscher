package host

import (
	"testing"

	"github.com/Herrscherd/herrscher/core/config"
)

func switchesWithoutEnv(string) string { return "" }

func TestStablePrefixIsOffWithoutFileVariableOrKey(t *testing.T) {
	root := t.TempDir()
	on, err := AgentStablePrefix(NewMessages(), root, "ada", "")
	if err != nil || on {
		t.Fatalf("AgentStablePrefix with no file and no variable = %v, %v; want false, nil", on, err)
	}
	daemon, err := stablePrefixSetting(NewMessages().owner, switchesWithoutEnv, config.Config{})
	if err != nil || daemon {
		t.Fatalf("stablePrefixSetting with no variable and no key = %v, %v; want false, nil", daemon, err)
	}
}

func TestContextDeltaIsOffWithoutFileVariableOrKey(t *testing.T) {
	daemon, err := contextDeltaSetting(NewMessages().owner, switchesWithoutEnv, config.Config{})
	if err != nil || daemon {
		t.Fatalf("contextDeltaSetting with no variable and no key = %v, %v; want false, nil", daemon, err)
	}
}
