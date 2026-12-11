package main

import (
	"bytes"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
)

func registryRefusing(prefix string) {
	contracts.Default = contracts.Registry{}
	contracts.Default.Register(contracts.Plugin{Manifest: contracts.Manifest{
		Kind:        "fake-refused",
		Category:    contracts.CategoryMemory,
		EnvPrefixes: []string{prefix},
	}})
}

func TestAPluginRefusedAtRegistrationStopsTheHost(t *testing.T) {
	saved := contracts.Default
	t.Cleanup(func() { contracts.Default = saved })
	contracts.Default = contracts.Registry{}
	var stderr bytes.Buffer
	if refuseRefusedPlugins(testMessages(), i18n.English, &stderr) {
		t.Fatal("a registry with no refusal must not stop the host")
	}
	registryRefusing("HOME")
	if !refuseRefusedPlugins(testMessages(), i18n.English, &stderr) {
		t.Fatal("a refused env prefix must stop the host at startup")
	}
	if !strings.Contains(stderr.String(), "HOME") || !strings.Contains(stderr.String(), "fake-refused") {
		t.Fatalf("stderr = %q, want the plugin and the refused prefix named", stderr.String())
	}
}

func TestAPluginWhoseSetupIsInvalidStopsTheHost(t *testing.T) {
	saved := contracts.Default
	t.Cleanup(func() { contracts.Default = saved })
	contracts.Default = contracts.Registry{}
	contracts.Default.Register(contracts.Plugin{
		Manifest: contracts.Manifest{Kind: "fake-setup", Category: contracts.CategoryMemory},
		Setup:    &contracts.SetupDeclaration{Module: "example.com/fake"},
	})
	var stderr bytes.Buffer
	if !refuseBrokenPlugins(testMessages(), i18n.English, &stderr) || !strings.Contains(stderr.String(), "fake-setup") {
		t.Fatalf("stderr = %q, want the host stopped and the plugin named", stderr.String())
	}
}

func TestARefusalCarriesItsCodeAndTypedParams(t *testing.T) {
	saved := contracts.Default
	t.Cleanup(func() { contracts.Default = saved })
	registryRefusing("HOME")
	refusals := contracts.Default.Refusals()
	if len(refusals) != 1 {
		t.Fatalf("Refusals() = %+v, want one refusal", refusals)
	}
	refusal := refusals[0]
	if refusal.Kind != "fake-refused" || refusal.Prefix != "HOME" || refusal.Rule != contracts.EnvPrefixShape {
		t.Fatalf("refusal = %+v, want kind fake-refused, prefix HOME, rule shape", refusal)
	}
	if got := envPrefixReasonKey(refusal.Rule); got != clitext.PluginEnvPrefixShape {
		t.Fatalf("reason key for rule shape = %q, want %q", got, clitext.PluginEnvPrefixShape)
	}
	params := refusedPluginParams(refusal, "the reason")
	want := clitext.Params{clitext.ParamKind: "fake-refused", clitext.ParamPrefix: "HOME", clitext.ParamReason: "the reason"}
	for name, value := range want {
		if params[name] != value {
			t.Fatalf("param %s = %q, want %q", name, params[name], value)
		}
	}
	if len(params) != len(want) {
		t.Fatalf("params = %v, want exactly %v", params, want)
	}
}

func TestEveryEnvPrefixRuleHasItsOwnReasonKey(t *testing.T) {
	rules := []contracts.EnvPrefixRule{contracts.EnvPrefixEmpty, contracts.EnvPrefixTooShort, contracts.EnvPrefixShape, contracts.EnvPrefixReserved}
	seen := make(map[clitext.Key]bool)
	for _, rule := range rules {
		key := envPrefixReasonKey(rule)
		if key == "" || seen[key] {
			t.Fatalf("rule %s has key %q, want a distinct key", rule, key)
		}
		seen[key] = true
	}
}

func TestARefusedPluginIsRenderedInFrench(t *testing.T) {
	saved := contracts.Default
	t.Cleanup(func() { contracts.Default = saved })
	registryRefusing("HOME")
	var stderr bytes.Buffer
	if !refuseRefusedPlugins(testMessages(), i18n.French, &stderr) {
		t.Fatal("a refused env prefix must stop the host at startup")
	}
	want := "herrscher : le plugin fake-refused est refusé, son préfixe d'environnement HOME ne doit contenir que des lettres majuscules, des chiffres et des tirets bas, commencer par une lettre et finir par un tiret bas ; corrigez son manifeste\n"
	if stderr.String() != want {
		t.Fatalf("stderr = %q, want %q", stderr.String(), want)
	}
}
