package host

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/config"
)

func writeAgentContextDelta(t *testing.T, root, name, setting string) {
	t.Helper()
	home := filepath.Join(root, name)
	if err := os.MkdirAll(home, 0o755); err != nil {
		t.Fatal(err)
	}
	if setting == "" {
		return
	}
	if err := os.WriteFile(filepath.Join(home, "context-delta"), []byte(setting+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func contextDeltaFor(t *testing.T, root, name, rawEnv string) bool {
	t.Helper()
	on, err := AgentContextDelta(NewMessages(), root, name, rawEnv)
	if err != nil {
		t.Fatalf("AgentContextDelta(%q, env %q) error %v", name, rawEnv, err)
	}
	return on
}

func TestAgentContextDeltaOnOverridesAnOffDaemonDefault(t *testing.T) {
	root := t.TempDir()
	writeAgentContextDelta(t, root, "ada", "on")
	if !contextDeltaFor(t, root, "ada", "0") {
		t.Fatal("an agent set to on must get the delta with the daemon default off")
	}
}

func TestAgentContextDeltaOffOverridesAnOnDaemonDefault(t *testing.T) {
	root := t.TempDir()
	writeAgentContextDelta(t, root, "bob", "off")
	if contextDeltaFor(t, root, "bob", "1") {
		t.Fatal("an agent set to off must keep every block with the daemon default on")
	}
}

func TestAgentContextDeltaInheritsTheDaemonDefaultWhenAbsentOrEmpty(t *testing.T) {
	root := t.TempDir()
	writeAgentContextDelta(t, root, "cy", "")
	writeAgentContextDelta(t, root, "dee", "  ")
	for _, name := range []string{"cy", "dee", "nobody"} {
		if !contextDeltaFor(t, root, name, "on") {
			t.Fatalf("agent %q with no usable file must inherit a daemon default of on", name)
		}
		if contextDeltaFor(t, root, name, "off") {
			t.Fatalf("agent %q with no usable file must inherit a daemon default of off", name)
		}
		if contextDeltaFor(t, root, name, "") {
			t.Fatalf("agent %q with no file and no env must be off", name)
		}
	}
}

func TestAgentContextDeltaRejectsAnUnknownFileValue(t *testing.T) {
	root := t.TempDir()
	writeAgentContextDelta(t, root, "eve", "maybe")
	_, err := AgentContextDelta(NewMessages(), root, "eve", "1")
	if err == nil {
		t.Fatal("an unknown context-delta file value must be an error, not an inherited default")
	}
	file := filepath.Join(root, "eve", "context-delta")
	english := NewMessages().Localize(clitext.NewMessages(), i18n.English, err).Error()
	if !strings.Contains(english, "takes on or off") || !strings.Contains(english, file) {
		t.Fatalf("English error = %q, want the file %q and the on or off rule", english, file)
	}
	french := NewMessages().Localize(clitext.NewMessages(), i18n.French, err).Error()
	if !strings.Contains(french, "accepte on ou off") || !strings.Contains(french, file) {
		t.Fatalf("French error = %q, want the file %q and the on ou off rule", french, file)
	}
}

func TestAgentContextDeltaRejectsAnUnknownEnvValue(t *testing.T) {
	root := t.TempDir()
	writeAgentContextDelta(t, root, "fay", "")
	_, err := AgentContextDelta(NewMessages(), root, "fay", "maybe")
	if err == nil {
		t.Fatal("an unknown HERRSCHER_CONTEXT_DELTA value must be an error")
	}
	french := NewMessages().Localize(clitext.NewMessages(), i18n.French, err).Error()
	if !strings.Contains(french, "HERRSCHER_CONTEXT_DELTA") || !strings.Contains(french, `"maybe"`) {
		t.Fatalf("French error = %q, want the variable and the value received", french)
	}
}

func TestContextDeltaSettingTakesTheConfigurationOnlyWhenEnvIsEmpty(t *testing.T) {
	yes := true
	configured := config.Config{ContextDelta: &config.ContextDeltaConfig{Enabled: &yes}}
	getenv := func(string) string { return "" }
	on, err := contextDeltaSetting(NewMessages().owner, getenv, configured)
	if err != nil || !on {
		t.Fatalf("contextDeltaSetting with empty env and enabled config = %v, %v; want true, nil", on, err)
	}
	off, err := contextDeltaSetting(NewMessages().owner, func(string) string { return "off" }, configured)
	if err != nil || off {
		t.Fatalf("contextDeltaSetting with env off = %v, %v; want false, nil", off, err)
	}
}

func TestContextDeltaSettingRejectsAnUnknownEnvValue(t *testing.T) {
	getenv := func(string) string { return "perhaps" }
	_, err := contextDeltaSetting(NewMessages().owner, getenv, config.Config{})
	if err == nil {
		t.Fatal("an unknown HERRSCHER_CONTEXT_DELTA must stop the daemon, not be read as configured")
	}
	english := NewMessages().Localize(clitext.NewMessages(), i18n.English, err).Error()
	if !strings.Contains(english, "takes on or off") || !strings.Contains(english, `"perhaps"`) {
		t.Fatalf("English error = %q, want the on or off rule and the value", english)
	}
}
