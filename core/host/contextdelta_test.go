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
	got := AgentContextDelta(clitext.NewMessages(), i18n.English, root, name, rawEnv)
	if got.Warning != "" {
		t.Fatalf("AgentContextDelta(%q, env %q) warned %q", name, rawEnv, got.Warning)
	}
	return got.On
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

func TestAgentContextDeltaReadsAnUnknownFileValueAsOffAndWarns(t *testing.T) {
	root := t.TempDir()
	writeAgentContextDelta(t, root, "eve", "maybe")
	file := filepath.Join(root, "eve", "context-delta")
	english := AgentContextDelta(clitext.NewMessages(), i18n.English, root, "eve", "1")
	if english.On || !strings.Contains(english.Warning, "neither on nor off") || !strings.Contains(english.Warning, file) || !strings.Contains(english.Warning, `"maybe"`) {
		t.Fatalf("AgentContextDelta = %+v, want off and a warning naming the file %q and the value", english, file)
	}
	french := AgentContextDelta(clitext.NewMessages(), i18n.French, root, "eve", "1")
	if french.On || !strings.Contains(french.Warning, "ni on ni off") || !strings.Contains(french.Warning, file) {
		t.Fatalf("AgentContextDelta in French = %+v, want off and the warning in French", french)
	}
}

func TestAgentContextDeltaCapsAnOversizedFileValueInItsWarning(t *testing.T) {
	root := t.TempDir()
	writeAgentContextDelta(t, root, "huge", strings.Repeat("x", 100000))
	got := AgentContextDelta(clitext.NewMessages(), i18n.English, root, "huge", "")
	if got.On || len(got.Warning) > 1000 || !strings.Contains(got.Warning, "…") {
		t.Fatalf("warning is %d bytes, want off and the value cut short", len(got.Warning))
	}
}

func TestAgentContextDeltaReadsAnUnknownEnvValueAsOffWithoutAWarning(t *testing.T) {
	root := t.TempDir()
	writeAgentContextDelta(t, root, "fay", "")
	if got := AgentContextDelta(clitext.NewMessages(), i18n.English, root, "fay", "maybe"); got.On || got.Warning != "" {
		t.Fatalf("AgentContextDelta with HERRSCHER_CONTEXT_DELTA maybe = %+v, want off, the daemon warns once at its start", got)
	}
}

func TestContextDeltaSettingTakesTheConfigurationOnlyWhenEnvIsEmpty(t *testing.T) {
	yes := true
	configured := config.Config{ContextDelta: &config.ContextDeltaConfig{Enabled: &yes}}
	getenv := func(string) string { return "" }
	on, ignored := contextDeltaSetting(getenv, configured)
	if ignored != nil || !on {
		t.Fatalf("contextDeltaSetting with empty env and enabled config = %v, %v; want true, nil", on, ignored)
	}
	off, ignored := contextDeltaSetting(func(string) string { return "off" }, configured)
	if ignored != nil || off {
		t.Fatalf("contextDeltaSetting with env off = %v, %v; want false, nil", off, ignored)
	}
}

func TestContextDeltaSettingReadsAnUnknownEnvValueAsOffAndListsIt(t *testing.T) {
	yes := true
	on, ignored := contextDeltaSetting(func(string) string { return " perhaps " }, config.Config{ContextDelta: &config.ContextDeltaConfig{Enabled: &yes}})
	if on || ignored == nil || ignored.Key != "HERRSCHER_CONTEXT_DELTA" || ignored.Value != "perhaps" || ignored.Fallback != config.FallbackOff {
		t.Fatalf("contextDeltaSetting with HERRSCHER_CONTEXT_DELTA perhaps = %v, %+v, want off and the value listed", on, ignored)
	}
}
