package manage

import (
	"path/filepath"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"

	_ "github.com/Herrscherd/herrscher-claude-backend"
	_ "github.com/Herrscherd/herrscher-codex-backend"
	_ "github.com/Herrscherd/herrscher-grok-backend"
)

func TestEveryBuiltInBackendScreenLabelsEachModeAndField(t *testing.T) {
	for _, kind := range []string{"claude", "codex", "grok"} {
		checkBuiltInScreenLabels(t, kind)
	}
}

func checkBuiltInScreenLabels(t *testing.T, kind string) {
	plugin, found := screenPlugin(kind)
	if !found {
		t.Fatalf("plugin %s is not compiled into the build", kind)
	}
	report := screenOf(clitext.NewMessages(), plugin, fixtureEnv(nil))
	if len(report.Modes) == 0 {
		t.Fatalf("%s declares no mode on its screen", kind)
	}
	for _, mode := range report.Modes {
		checkScreenModeLabels(t, kind, mode)
	}
}

func checkScreenModeLabels(t *testing.T, kind string, mode screenMode) {
	if mode.Label == "" {
		t.Fatalf("%s has a mode without label", kind)
	}
	for _, field := range mode.Fields {
		if field.Label == "" {
			t.Fatalf("%s has a field %q without label", kind, field.Key)
		}
	}
}

func TestAKeyModeWithoutLabelFallsBackToTheAPIKeyText(t *testing.T) {
	mode := contracts.SetupMode{Form: contracts.LoginKey, Fields: []contracts.SetupField{{Key: "key"}}}
	label, _ := modeTexts(&mode)
	if label != clitext.SetupAPIKey {
		t.Fatalf("mode label = %q, want %q", label, clitext.SetupAPIKey)
	}
	if got := fieldLabel(&mode, &mode.Fields[0]); got != clitext.SetupAPIKey {
		t.Fatalf("field label = %q, want %q", got, clitext.SetupAPIKey)
	}
}

func TestAPathSettingReachesValidateWithItsHomeExpanded(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	var received contracts.PluginConfig
	screen := &contracts.SetupScreen{
		Validate: func(config contracts.PluginConfig) *contracts.SetupMessage {
			received = config
			return nil
		},
		Modes: []contracts.SetupMode{{Fields: []contracts.SetupField{{Key: "dir", Env: envLedgerDir, Path: true}}}},
	}
	plugin := fixturePlugin(catMemory, kindLedger, 0, true, nil, screen)
	plugin.Manifest.Config = []contracts.Setting{{Key: "dir", Env: envLedgerDir}}
	report := screenOf(clitext.NewMessages(), &plugin, fixtureEnv(map[string]string{envLedgerDir: "~/.ledger"}))
	if report.Modes == nil {
		t.Fatal("the screen has no modes")
	}
	if got, want := received.Settings["dir"], filepath.Join(home, ".ledger"); got != want {
		t.Fatalf("validate received dir = %q, want %q", got, want)
	}
}

func TestASummaryFieldCountsAsConfiguredEvenWithAMissingRequiredField(t *testing.T) {
	screen := &contracts.SetupScreen{Modes: []contracts.SetupMode{{Fields: []contracts.SetupField{
		{Key: "dir", Env: envLedgerDir, Summary: true, Placeholder: ledgerPlaceholder},
		{Key: "key", Env: envCypressKey, Required: true},
	}}}}
	plugin := fixturePlugin(catMemory, kindLedger, 0, true, nil, screen)
	if !fixtureScreenOf(t, &plugin, nil).Configured {
		t.Fatal("the summary field shows a value, so the mode is configured")
	}
}

func TestAMissingRequiredFieldWithoutSummaryIsNotConfigured(t *testing.T) {
	screen := &contracts.SetupScreen{Modes: []contracts.SetupMode{{Fields: []contracts.SetupField{
		{Key: "key", Env: envCypressKey, Required: true},
	}}}}
	plugin := fixturePlugin(catMemory, kindLedger, 0, true, nil, screen)
	if fixtureScreenOf(t, &plugin, nil).Configured {
		t.Fatal("a required field without value must leave the mode unconfigured")
	}
}

func TestASecretLookingEnvIsNeverExposedEvenWhenNotMarkedSecret(t *testing.T) {
	screen := &contracts.SetupScreen{Modes: []contracts.SetupMode{{Fields: []contracts.SetupField{
		{Key: "token", Env: "SERVICE_TOKEN"},
		{Key: "id", Env: "SERVICE_ID"},
	}}}}
	plugin := fixturePlugin(catMemory, kindLedger, 0, true, nil, screen)
	values := map[string]string{"SERVICE_TOKEN": screenSecretValue, "SERVICE_ID": "42"}
	fields := fixtureScreenOf(t, &plugin, values).Modes[0].Fields
	if !fields[0].Set || fields[0].Value != "" {
		t.Fatalf("token field = %+v, want set without value", fields[0])
	}
	if !fields[1].Set || fields[1].Value != "42" {
		t.Fatalf("id field = %+v, want value 42", fields[1])
	}
}

func fixtureScreenOf(t *testing.T, plugin *contracts.Plugin, values map[string]string) screenReport {
	t.Helper()
	return screenOf(clitext.NewMessages(), plugin, fixtureEnv(values))
}

func TestAValueWithoutAnEnvironmentNameIsExposedAsItIs(t *testing.T) {
	if got := exposedValue("", false, "https://forge.example"); got != "https://forge.example" {
		t.Fatalf("exposedValue = %q, want the value itself", got)
	}
}
