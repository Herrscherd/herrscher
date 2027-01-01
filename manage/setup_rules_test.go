package manage

import (
	"path/filepath"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/backend"
	"github.com/Herrscherd/herrscher-contracts/plugin"
	"github.com/Herrscherd/herrscher/core/clitext"
)

func TestAKeyModeWithoutLabelFallsBackToTheAPIKeyText(t *testing.T) {
	mode := plugin.SetupMode{Form: backend.LoginKey, Fields: []plugin.SetupField{{Key: "key"}}}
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
	screen := &plugin.SetupScreen{
		Validate: func(config contracts.PluginConfig) *plugin.SetupMessage {
			received = config
			return nil
		},
		Modes: []plugin.SetupMode{{Fields: []plugin.SetupField{{Key: "dir", Env: envLedgerDir, Path: true}}}},
	}
	declared := fixturePlugin(catMemory, kindLedger, 0, true, nil, screen)
	declared.Manifest.Config = []contracts.Setting{{Key: "dir", Env: envLedgerDir}}
	report := screenOf(clitext.NewMessages(), &declared, fixtureEnv(map[string]string{envLedgerDir: "~/.ledger"}))
	if report.Modes == nil {
		t.Fatal("the screen has no modes")
	}
	if got, want := received.Settings["dir"], filepath.Join(home, ".ledger"); got != want {
		t.Fatalf("validate received dir = %q, want %q", got, want)
	}
}

func TestASummaryFieldCountsAsConfiguredEvenWithAMissingRequiredField(t *testing.T) {
	screen := &plugin.SetupScreen{Modes: []plugin.SetupMode{{Fields: []plugin.SetupField{
		{Key: "dir", Env: envLedgerDir, Summary: true, Placeholder: ledgerPlaceholder},
		{Key: "key", Env: envCypressKey, Required: true},
	}}}}
	declared := fixturePlugin(catMemory, kindLedger, 0, true, nil, screen)
	if !fixtureScreenOf(t, &declared, nil).Configured {
		t.Fatal("the summary field shows a value, so the mode is configured")
	}
}

func TestAMissingRequiredFieldWithoutSummaryIsNotConfigured(t *testing.T) {
	screen := &plugin.SetupScreen{Modes: []plugin.SetupMode{{Fields: []plugin.SetupField{
		{Key: "key", Env: envCypressKey, Required: true},
	}}}}
	declared := fixturePlugin(catMemory, kindLedger, 0, true, nil, screen)
	if fixtureScreenOf(t, &declared, nil).Configured {
		t.Fatal("a required field without value must leave the mode unconfigured")
	}
}

func TestASecretLookingEnvIsNeverExposedEvenWhenNotMarkedSecret(t *testing.T) {
	screen := &plugin.SetupScreen{Modes: []plugin.SetupMode{{Fields: []plugin.SetupField{
		{Key: "token", Env: "SERVICE_TOKEN"},
		{Key: "id", Env: "SERVICE_ID"},
	}}}}
	declared := fixturePlugin(catMemory, kindLedger, 0, true, nil, screen)
	values := map[string]string{"SERVICE_TOKEN": screenSecretValue, "SERVICE_ID": "42"}
	fields := fixtureScreenOf(t, &declared, values).Modes[0].Fields
	if !fields[0].Set || fields[0].Value != "" {
		t.Fatalf("token field = %+v, want set without value", fields[0])
	}
	if !fields[1].Set || fields[1].Value != "42" {
		t.Fatalf("id field = %+v, want value 42", fields[1])
	}
}

func fixtureScreenOf(t *testing.T, declared *plugin.Plugin, values map[string]string) screenReport {
	t.Helper()
	return screenOf(clitext.NewMessages(), declared, fixtureEnv(values))
}

func TestAValueWithoutAnEnvironmentNameIsExposedAsItIs(t *testing.T) {
	if got := exposedValue("", false, "https://forge.example"); got != "https://forge.example" {
		t.Fatalf("exposedValue = %q, want the value itself", got)
	}
}
