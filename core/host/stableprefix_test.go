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
	got := AgentStablePrefix(clitext.NewMessages(), i18n.English, root, name, rawEnv)
	if got.Warning != "" {
		t.Fatalf("AgentStablePrefix(%q, env %q) warned %q", name, rawEnv, got.Warning)
	}
	return got.On
}

func TestAgentStablePrefixOffIgnoresAnUnreadableConfig(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	state := t.TempDir()
	t.Setenv("HERRSCHER_STATE_DIR", state)
	if err := os.WriteFile(filepath.Join(state, "config.json"), []byte(`{"stablePrefix":`), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := AgentStablePrefix(clitext.NewMessages(), i18n.English, t.TempDir(), "nobody", ""); got.On || got.Warning != "" {
		t.Fatalf("AgentStablePrefix with an unreadable config.json and no switch = %+v, want off without a warning", got)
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

func TestAgentStablePrefixReadsAnUnknownFileValueAsOffAndWarns(t *testing.T) {
	root := t.TempDir()
	writeAgentStablePrefix(t, root, "eve", "maybe")
	file := filepath.Join(root, "eve", agent.StablePrefixFile)
	english := AgentStablePrefix(clitext.NewMessages(), i18n.English, root, "eve", "1")
	if english.On || !strings.Contains(english.Warning, "neither on nor off") || !strings.Contains(english.Warning, file) || !strings.Contains(english.Warning, `"maybe"`) {
		t.Fatalf("AgentStablePrefix = %+v, want off and a warning naming the file %q and the value", english, file)
	}
	french := AgentStablePrefix(clitext.NewMessages(), i18n.French, root, "eve", "1")
	if french.On || !strings.Contains(french.Warning, "ni on ni off") || !strings.Contains(french.Warning, file) {
		t.Fatalf("AgentStablePrefix in French = %+v, want off and the warning in French", french)
	}
}

func TestAgentStablePrefixReadsAnUnknownEnvValueAsOffWithoutAWarning(t *testing.T) {
	root := t.TempDir()
	writeAgentStablePrefix(t, root, "fay", "")
	if got := AgentStablePrefix(clitext.NewMessages(), i18n.English, root, "fay", "maybe"); got.On || got.Warning != "" {
		t.Fatalf("AgentStablePrefix with HERRSCHER_STABLE_PREFIX maybe = %+v, want off, the daemon warns once at its start", got)
	}
}

func TestStablePrefixSettingTakesTheConfigurationOnlyWhenEnvIsEmpty(t *testing.T) {
	yes := true
	configured := config.Config{StablePrefix: &config.StablePrefixConfig{Enabled: &yes}}
	on, ignored := stablePrefixSetting(func(string) string { return "" }, configured)
	if ignored != nil || !on {
		t.Fatalf("stablePrefixSetting with empty env and enabled config = %v, %v; want true, nil", on, ignored)
	}
	off, ignored := stablePrefixSetting(func(string) string { return "off" }, configured)
	if ignored != nil || off {
		t.Fatalf("stablePrefixSetting with env off = %v, %v; want false, nil", off, ignored)
	}
}

func TestStablePrefixSettingReadsAnUnknownEnvValueAsOffAndListsIt(t *testing.T) {
	yes := true
	on, ignored := stablePrefixSetting(func(string) string { return " perhaps " }, config.Config{StablePrefix: &config.StablePrefixConfig{Enabled: &yes}})
	if on || ignored == nil || ignored.Key != "HERRSCHER_STABLE_PREFIX" || ignored.Value != "perhaps" || ignored.Fallback != config.FallbackOff {
		t.Fatalf("stablePrefixSetting with HERRSCHER_STABLE_PREFIX perhaps = %v, %+v, want off and the value listed", on, ignored)
	}
}
