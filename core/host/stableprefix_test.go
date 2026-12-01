package host

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
)

func isolateStablePrefixConfig(t *testing.T, body string) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	state := t.TempDir()
	t.Setenv("HERRSCHER_STATE_DIR", state)
	if body == "" {
		return
	}
	if err := os.WriteFile(filepath.Join(state, "config.json"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func writeAgentStablePrefix(t *testing.T, root, name, setting string) {
	t.Helper()
	home := filepath.Join(root, name)
	if err := os.MkdirAll(home, 0o755); err != nil {
		t.Fatal(err)
	}
	if setting == "" {
		return
	}
	if err := os.WriteFile(filepath.Join(home, "stable-prefix"), []byte(setting+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func stablePrefixFor(t *testing.T, root, name string) bool {
	t.Helper()
	on, err := AgentStablePrefix(NewMessages(), root, name)
	if err != nil {
		t.Fatalf("AgentStablePrefix(%q) error %v", name, err)
	}
	return on
}

func TestAgentStablePrefixOnOverridesAnOffConfig(t *testing.T) {
	isolateStablePrefixConfig(t, `{"stablePrefix":{"enabled":false}}`)
	root := t.TempDir()
	writeAgentStablePrefix(t, root, "ada", "on")
	if !stablePrefixFor(t, root, "ada") {
		t.Fatal("an agent set to on must get the stable prefix with the config off")
	}
}

func TestAgentStablePrefixOffOverridesAnOnConfig(t *testing.T) {
	isolateStablePrefixConfig(t, `{"stablePrefix":{"enabled":true}}`)
	root := t.TempDir()
	writeAgentStablePrefix(t, root, "bob", "off")
	if stablePrefixFor(t, root, "bob") {
		t.Fatal("an agent set to off must keep the historical order with the config on")
	}
}

func TestAgentStablePrefixInheritsTheConfigWhenAbsentOrEmpty(t *testing.T) {
	root := t.TempDir()
	writeAgentStablePrefix(t, root, "cy", "")
	writeAgentStablePrefix(t, root, "dee", "  ")
	t.Run("config on", func(t *testing.T) {
		isolateStablePrefixConfig(t, `{"stablePrefix":{"enabled":true}}`)
		for _, name := range []string{"cy", "dee", "nobody"} {
			if !stablePrefixFor(t, root, name) {
				t.Fatalf("agent %q with no usable file must inherit a config of on", name)
			}
		}
	})
	t.Run("config off", func(t *testing.T) {
		isolateStablePrefixConfig(t, `{"stablePrefix":{"enabled":false}}`)
		for _, name := range []string{"cy", "dee", "nobody"} {
			if stablePrefixFor(t, root, name) {
				t.Fatalf("agent %q with no usable file must inherit a config of off", name)
			}
		}
	})
}

func TestAgentStablePrefixIsOffWithoutConfigOrFile(t *testing.T) {
	isolateStablePrefixConfig(t, "")
	if stablePrefixFor(t, t.TempDir(), "nobody") {
		t.Fatal("the stable prefix must be off when neither the config nor the agent asks for it")
	}
}

func TestAgentStablePrefixRejectsAnUnknownFileValue(t *testing.T) {
	isolateStablePrefixConfig(t, "")
	root := t.TempDir()
	writeAgentStablePrefix(t, root, "eve", "maybe")
	_, err := AgentStablePrefix(NewMessages(), root, "eve")
	if err == nil {
		t.Fatal("an unknown stable-prefix file value must be an error, not an inherited default")
	}
	file := filepath.Join(root, "eve", "stable-prefix")
	english := NewMessages().Localize(clitext.NewMessages(), i18n.English, err).Error()
	if !strings.Contains(english, "takes on or off") || !strings.Contains(english, file) {
		t.Fatalf("English error = %q, want the file %q and the on or off rule", english, file)
	}
	french := NewMessages().Localize(clitext.NewMessages(), i18n.French, err).Error()
	if !strings.Contains(french, "accepte on ou off") || !strings.Contains(french, file) {
		t.Fatalf("French error = %q, want the file %q and the on ou off rule", french, file)
	}
}
