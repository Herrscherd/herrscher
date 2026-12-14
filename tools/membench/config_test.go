package main

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
)

func fakeBinary(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "herrscher")
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	return path
}

func noEnv(string) string { return "" }

func flagsWith(binary string, extra ...string) []string {
	return append([]string{"-herrscher", binary, "-model", testModel, "-vault-env", testVaultEnv, "-consolidate-env", testConsolidateEnv, "-memory-agent-env", testMemoryAgentEnv}, extra...)
}

func TestParseConfigRejectsBadFlags(t *testing.T) {
	binary := fakeBinary(t)
	withBudget := flagsWith(binary, "-budget-tokens", "10", "-reserve-tokens", "5")
	cases := []struct {
		name string
		args []string
		key  msgKey
	}{
		{"missing budget", flagsWith(binary), msgErrBudgetMissing},
		{"credentials without config variable", append(append([]string{}, withBudget...), "-credentials", "/nonexistent/credentials.json"), msgErrFlagMissing},
		{"environment entry without a name", append(append([]string{}, withBudget...), "-env", "=value"), msgErrFlagValue},
		{"environment entry without a value separator", append(append([]string{}, withBudget...), "-env", "NAME"), msgErrFlagValue},
		{"negative tokens", flagsWith(binary, "-budget-tokens", "-5"), msgErrFlagValue},
		{"unknown setting", append(append([]string{}, withBudget...), "-settings", "bogus"), msgErrFlagValue},
		{"unknown format", append(append([]string{}, withBudget...), "-format", "xml"), msgErrFlagValue},
		{"max turns below three", append(append([]string{}, withBudget...), "-max-turns", "2"), msgErrFlagValue},
		{"missing binary", flagsWith("/nonexistent/membench-herrscher", "-budget-tokens", "10", "-reserve-tokens", "5"), msgErrHerrscherAbsent},
		{"reserve above the ceiling", flagsWith(binary, "-budget-tokens", "10", "-reserve-tokens", "20"), msgErrReserveCeiling},
		{"default reserve above a small ceiling", flagsWith(binary, "-budget-tokens", "10"), msgErrReserveCeiling},
		{"reserve usd above the ceiling", flagsWith(binary, "-budget-usd", "1", "-reserve-usd", "2"), msgErrReserveCeiling},
		{"zero reserve under a ceiling", append(append([]string{}, withBudget...), "-reserve-tokens", "0"), msgErrFlagValue},
		{"api key variable unset", append(append([]string{}, withBudget...), "-api-key-env", "MEMBENCH_ABSENT"), msgErrFlagValue},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := parseConfig(tc.args, io.Discard, loadCatalogue(), i18n.English, noEnv)
			known, ok := errors.AsType[messageError](err)
			if !ok || known.key != tc.key {
				t.Errorf("error %v, want key %s", err, tc.key)
			}
		})
	}
}

func TestParseConfigNamesTheMissingVariable(t *testing.T) {
	binary := fakeBinary(t)
	budget := []string{"-budget-tokens", "10", "-reserve-tokens", "5"}
	cases := []struct {
		name string
		args []string
	}{
		{nameModel, []string{"-herrscher", binary, "-vault-env", testVaultEnv, "-consolidate-env", testConsolidateEnv, "-memory-agent-env", testMemoryAgentEnv}},
		{nameVaultEnv, []string{"-herrscher", binary, "-model", testModel, "-consolidate-env", testConsolidateEnv, "-memory-agent-env", testMemoryAgentEnv}},
		{nameConsolidateEnv, []string{"-herrscher", binary, "-model", testModel, "-vault-env", testVaultEnv, "-memory-agent-env", testMemoryAgentEnv}},
		{nameMemoryAgentEnv, []string{"-herrscher", binary, "-model", testModel, "-vault-env", testVaultEnv, "-consolidate-env", testConsolidateEnv}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := parseConfig(append(tc.args, budget...), io.Discard, loadCatalogue(), i18n.English, noEnv)
			known, ok := errors.AsType[messageError](err)
			if !ok || known.key != msgErrFlagMissing {
				t.Fatalf("error %v, want key %s", err, msgErrFlagMissing)
			}
			if got := known.params[paramName]; got != tc.name {
				t.Errorf("missing name %v, want %q", got, tc.name)
			}
		})
	}
}

func TestParseConfigReadsTheAPIKeyFromTheNamedVariable(t *testing.T) {
	const secret = "placeholder-key"
	getenv := func(name string) string {
		if name == "MEMBENCH_KEY" {
			return secret
		}
		return ""
	}
	cfg, err := parseConfig(flagsWith(fakeBinary(t), "-budget-tokens", "10", "-reserve-tokens", "5", "-api-key-env", "MEMBENCH_KEY"), io.Discard, loadCatalogue(), i18n.English, getenv)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.apiKey != secret {
		t.Errorf("api key %q, want the value of the named variable", cfg.apiKey)
	}
}

func TestParseConfigCarriesTheNamedVariablesAndTheExtraEnvironment(t *testing.T) {
	args := flagsWith(fakeBinary(t), "-budget-usd", "2", "-config-env", testConfigEnv, "-env", "FEATURE_FLAG=on", "-env", "OTHER=1")
	cfg, err := parseConfig(args, io.Discard, loadCatalogue(), i18n.English, noEnv)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.vaultEnv != testVaultEnv || cfg.configEnv != testConfigEnv {
		t.Errorf("variables %q and %q, want %q and %q", cfg.consolidateEnv, cfg.memoryAgentEnv, testConsolidateEnv, testMemoryAgentEnv)
	}
	if want := []string{"FEATURE_FLAG=on", "OTHER=1"}; !slices.Equal(cfg.extraEnv, want) {
		t.Errorf("extra environment %v, want %v", cfg.extraEnv, want)
	}
}

func TestParseConfigKeepsTheDefaultReserveBelowTheCeiling(t *testing.T) {
	cfg, err := parseConfig(flagsWith(fakeBinary(t), "-budget-usd", "2"), io.Discard, loadCatalogue(), i18n.English, noEnv)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.reserve.usd != defaultReserveUSD {
		t.Errorf("usd reserve %v, want the documented default %v", cfg.reserve.usd, defaultReserveUSD)
	}
}

func TestParseConfigAcceptsASelectedSetting(t *testing.T) {
	cfg, err := parseConfig(flagsWith(fakeBinary(t), "-budget-usd", "2", "-settings", "report,raw-archive"), io.Discard, loadCatalogue(), i18n.English, noEnv)
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.settings) != 2 || cfg.settings[0].env != "MEMORY_REPORT_ENABLED" || cfg.settings[1].env != "MEMORY_RAW_ARCHIVE" {
		t.Errorf("settings %+v, want report then raw-archive", cfg.settings)
	}
	if cfg.model != testModel || cfg.budget.usd != 2 {
		t.Errorf("model %q, budget %+v; want the requested model and a two dollar budget", cfg.model, cfg.budget)
	}
}

func TestParseConfigResolvesARelativeBinaryToAnAbsolutePath(t *testing.T) {
	binary := fakeBinary(t)
	t.Chdir(filepath.Dir(binary))
	cfg, err := parseConfig(flagsWith("./herrscher", "-budget-usd", "2"), io.Discard, loadCatalogue(), i18n.English, noEnv)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.binary != binary {
		t.Errorf("binary %q, want %q so a run started from its own home still finds it", cfg.binary, binary)
	}
}

func TestLangFlagAcceptsAHumanLocaleSpelling(t *testing.T) {
	for _, raw := range []string{"FR", "fr_FR", "fr-FR", "fr_FR.UTF-8"} {
		cfg, err := parseConfig(flagsWith(fakeBinary(t), "-budget-tokens", "10", "-reserve-tokens", "5", "-api-key-env", "MEMBENCH_KEY", "-lang", raw), io.Discard, loadCatalogue(), i18n.English, func(string) string { return "key" })
		if err != nil {
			t.Fatalf("-lang %s: %v", raw, err)
		}
		if cfg.lang != i18n.French {
			t.Fatalf("-lang %s = %v, want French", raw, cfg.lang)
		}
	}
}
