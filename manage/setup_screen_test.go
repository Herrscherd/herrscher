package manage

import (
	"encoding/json"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
)

const screenSecretValue = "sk-screen-secret-value"

func fixtureEnv(values map[string]string) func(string) string {
	return func(name string) string { return values[name] }
}

func fixtureScreen(t *testing.T, index int, values map[string]string) screenReport {
	t.Helper()
	plugins := fixturePlugins()
	return screenOf(clitext.NewMessages(), &plugins[index], fixtureEnv(values))
}

func screenJSON(t *testing.T, report screenReport) string {
	t.Helper()
	raw, err := json.Marshal(report)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func TestAPluginWithoutAScreenReturnsAnExplicitEmptyScreen(t *testing.T) {
	report := fixtureScreen(t, 8, nil)
	if report.Declared || len(report.Modes) != 0 || report.Configured {
		t.Fatalf("report = %+v, want an undeclared empty screen", report)
	}
	if !strings.Contains(screenJSON(t, report), `"modes":[]`) {
		t.Fatalf("modes must encode as an empty array, got %s", screenJSON(t, report))
	}
}

func TestASecretValueIsNeverReturnedOnlyItsPresence(t *testing.T) {
	report := fixtureScreen(t, 0, map[string]string{envBanyanKey: screenSecretValue})
	raw := screenJSON(t, report)
	if strings.Contains(raw, screenSecretValue) {
		t.Fatalf("the secret leaked in %s", raw)
	}
	key := report.Modes[1].Fields[0]
	if !key.Secret || !key.Set || key.Value != "" {
		t.Fatalf("key field = %+v, want a secret that is set with no value", key)
	}
}

func TestAPlainValueIsReturnedWhenSet(t *testing.T) {
	screen := &contracts.SetupScreen{Modes: []contracts.SetupMode{{Fields: []contracts.SetupField{{Key: "zone", Env: "TZ", Label: "fixture.user"}}}}}
	plugin := fixturePlugin(catMemory, kindLedger, 0, true, nil, screen)
	report := screenOf(clitext.NewMessages(), &plugin, fixtureEnv(map[string]string{"TZ": "Europe/Paris"}))
	zone := report.Modes[0].Fields[0]
	if zone.Secret || !zone.Set || zone.Value != "Europe/Paris" {
		t.Fatalf("zone field = %+v, want the plain value Europe/Paris", zone)
	}
}

func TestAnUnclassifiedValueIsMaskedEvenWhenNotSecret(t *testing.T) {
	report := fixtureScreen(t, 5, map[string]string{envLagoonUser: "alice"})
	user := report.Modes[0].Fields[1]
	if !user.Set || user.Value != "" {
		t.Fatalf("user field = %+v, want it set with its value masked", user)
	}
}

func TestTheScreenIsConfiguredOnlyWhenItsRequiredFieldsAreSet(t *testing.T) {
	if fixtureScreen(t, 6, nil).Configured {
		t.Fatal("a screen whose required token is unset must not be configured")
	}
	if !fixtureScreen(t, 6, map[string]string{envHarborToken: screenSecretValue}).Configured {
		t.Fatal("a screen whose required token is set must be configured")
	}
}

func TestTheSelectedModeIsTheOneHoldingASavedField(t *testing.T) {
	if selected := fixtureScreen(t, 0, nil).Selected; selected != 0 {
		t.Fatalf("selected = %d without saved settings, want the first mode", selected)
	}
	if selected := fixtureScreen(t, 0, map[string]string{envBanyanKey: screenSecretValue}).Selected; selected != 1 {
		t.Fatalf("selected = %d with a saved key, want the key mode", selected)
	}
}

func TestTheLoginCommandIsOnlyGivenToAModeThatSignsIn(t *testing.T) {
	report := fixtureScreen(t, 0, nil)
	if len(report.Modes[0].Login) == 0 || report.Modes[1].Login != nil {
		t.Fatalf("login = %v / %v, want the browser mode to carry it and the key mode not", report.Modes[0].Login, report.Modes[1].Login)
	}
}

func TestAnUnknownPluginIsNotFound(t *testing.T) {
	if _, found := screenPlugin("no-such-plugin"); found {
		t.Fatal("an unknown plugin name was found")
	}
}

func TestThePluginsValidateDecidesWhetherTheScreenIsConfigured(t *testing.T) {
	if fixtureScreen(t, 5, map[string]string{envLagoonToken: screenSecretValue, envLagoonUser: "alice"}).Configured {
		t.Fatal("a configuration that the plugin refuses must not be configured")
	}
	if !fixtureScreen(t, 5, map[string]string{envLagoonToken: screenSecretValue, envLagoonUser: "42"}).Configured {
		t.Fatal("a configuration the plugin accepts must be configured")
	}
}
