package host

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/internal/agent"
)

func writeAgentStablePrefix(t *testing.T, root, name, setting string) {
	t.Helper()
	home := filepath.Join(root, name)
	if err := os.MkdirAll(home, 0o755); err != nil {
		t.Fatal(err)
	}
	if setting == "" {
		return
	}
	if err := os.WriteFile(filepath.Join(home, agent.StablePrefixFile), []byte(setting+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func stablePrefixFor(t *testing.T, root, name, rawEnv string) bool {
	t.Helper()
	on, err := AgentStablePrefix(NewMessages(), root, name, rawEnv)
	if err != nil {
		t.Fatalf("AgentStablePrefix(%q, env %q) error %v", name, rawEnv, err)
	}
	return on
}

func TestAgentStablePrefixOffIgnoresAnUnreadableConfig(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	state := t.TempDir()
	t.Setenv("HERRSCHER_STATE_DIR", state)
	if err := os.WriteFile(filepath.Join(state, "config.json"), []byte(`{"stablePrefix":`), 0o600); err != nil {
		t.Fatal(err)
	}
	on, err := AgentStablePrefix(NewMessages(), t.TempDir(), "nobody", "")
	if err != nil || on {
		t.Fatalf("AgentStablePrefix with an unreadable config.json and no switch = %v, %v; want false, nil", on, err)
	}
}

func TestAgentStablePrefixOnOverridesAnOffDaemonDefault(t *testing.T) {
	root := t.TempDir()
	writeAgentStablePrefix(t, root, "ada", "on")
	if !stablePrefixFor(t, root, "ada", "0") {
		t.Fatal("an agent set to on must get the stable prefix with the daemon default off")
	}
}

func TestAgentStablePrefixOffOverridesAnOnDaemonDefault(t *testing.T) {
	root := t.TempDir()
	writeAgentStablePrefix(t, root, "bob", "off")
	if stablePrefixFor(t, root, "bob", "1") {
		t.Fatal("an agent set to off must keep the historical order with the daemon default on")
	}
}

func TestAgentStablePrefixInheritsTheDaemonDefaultWhenAbsentOrEmpty(t *testing.T) {
	root := t.TempDir()
	writeAgentStablePrefix(t, root, "cy", "")
	writeAgentStablePrefix(t, root, "dee", "  ")
	for _, name := range []string{"cy", "dee", "nobody"} {
		if !stablePrefixFor(t, root, name, "1") {
			t.Fatalf("agent %q with no usable file must inherit a daemon default of on", name)
		}
		if stablePrefixFor(t, root, name, "") {
			t.Fatalf("agent %q with no usable file must inherit an unset daemon default as off", name)
		}
	}
}

func TestAgentStablePrefixRejectsAnUnknownFileValue(t *testing.T) {
	root := t.TempDir()
	writeAgentStablePrefix(t, root, "eve", "maybe")
	_, err := AgentStablePrefix(NewMessages(), root, "eve", "1")
	if err == nil {
		t.Fatal("an unknown stable-prefix file value must be an error, not an inherited default")
	}
	file := filepath.Join(root, "eve", agent.StablePrefixFile)
	english := NewMessages().Localize(clitext.NewMessages(), i18n.English, err).Error()
	if !strings.Contains(english, "takes on or off") || !strings.Contains(english, file) {
		t.Fatalf("English error = %q, want the file %q and the on or off rule", english, file)
	}
	french := NewMessages().Localize(clitext.NewMessages(), i18n.French, err).Error()
	if !strings.Contains(french, "accepte on ou off") || !strings.Contains(french, file) {
		t.Fatalf("French error = %q, want the file %q and the on ou off rule", french, file)
	}
}

func TestAgentStablePrefixRejectsAnUnknownEnvValue(t *testing.T) {
	root := t.TempDir()
	writeAgentStablePrefix(t, root, "fay", "")
	_, err := AgentStablePrefix(NewMessages(), root, "fay", "maybe")
	if err == nil {
		t.Fatal("an unknown HERRSCHER_STABLE_PREFIX value must be an error")
	}
	french := NewMessages().Localize(clitext.NewMessages(), i18n.French, err).Error()
	if !strings.Contains(french, "HERRSCHER_STABLE_PREFIX") || !strings.Contains(french, `"maybe"`) {
		t.Fatalf("French error = %q, want the variable and the value received", french)
	}
}

func TestStablePrefixSettingTakesTheConfigurationOnlyWhenEnvIsEmpty(t *testing.T) {
	yes := true
	configured := config.Config{StablePrefix: &config.StablePrefixConfig{Enabled: &yes}}
	on, err := stablePrefixSetting(NewMessages().owner, func(string) string { return "" }, configured)
	if err != nil || !on {
		t.Fatalf("stablePrefixSetting with empty env and enabled config = %v, %v; want true, nil", on, err)
	}
	off, err := stablePrefixSetting(NewMessages().owner, func(string) string { return "off" }, configured)
	if err != nil || off {
		t.Fatalf("stablePrefixSetting with env off = %v, %v; want false, nil", off, err)
	}
}

func TestStablePrefixSettingRejectsAnUnknownEnvValue(t *testing.T) {
	_, err := stablePrefixSetting(NewMessages().owner, func(string) string { return "perhaps" }, config.Config{})
	if err == nil {
		t.Fatal("an unknown HERRSCHER_STABLE_PREFIX must stop the daemon, not be read as configured")
	}
	english := NewMessages().Localize(clitext.NewMessages(), i18n.English, err).Error()
	if !strings.Contains(english, "takes on or off") || !strings.Contains(english, `"perhaps"`) {
		t.Fatalf("English error = %q, want the on or off rule and the value", english)
	}
}
