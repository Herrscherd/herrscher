package host

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/health"
	"github.com/Herrscherd/herrscher/core/internal/tailscale"
)

const configWithIgnoredValues = `{"compactAt": 150, "contextLimits": {"cedar": 0}, "contextDelta": {"enabled": "yes"}, "deviceListen": "host:0"}`

func writeConfig(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestTheDaemonStartsBesideIgnoredValuesAndWarnsOnceForEach(t *testing.T) {
	t.Setenv(EnvContextDelta, "")
	var warnings bytes.Buffer
	options := Options{ConfigPath: writeConfig(t, configWithIgnoredValues), Warnings: &warnings, Language: i18n.English}
	settings, err := hubSettingsBeforeState(t.Context(), newHostMessages(), options, tailscale.Client{})
	if err != nil {
		t.Fatalf("start settings beside ignored values: %v", err)
	}
	if settings.contextDelta || len(settings.routes.hosts) != 0 {
		t.Fatalf("context delta %v, device routes %v, want both off", settings.contextDelta, settings.routes.hosts)
	}
	out := warnings.String()
	for _, want := range []string{
		`config.json compactAt is "150"`,
		`config.json contextLimits.cedar is "0"`,
		`config.json contextDelta is "yes"`,
		`config.json deviceListen is "host:0"`,
	} {
		if strings.Count(out, want) != 1 {
			t.Fatalf("warnings:\n%s\nwant %q once", out, want)
		}
	}
	if strings.Count(out, "\n") != 4 || !strings.Contains(out, "so it reads it as off") || !strings.Contains(out, "unset, its built-in default applying") {
		t.Fatalf("warnings:\n%s\nwant one line per value naming its fallback", out)
	}
	if _, err := loadHubConfig(newHostMessages(), options.ConfigPath); err != nil || strings.Count(warnings.String(), "\n") != 4 {
		t.Fatalf("a later read of the config = %v, warnings:\n%s\nwant no warning repeated", err, warnings.String())
	}
}

func TestTheDaemonStartsBesideABadSwitchVariableAndWarnsOnce(t *testing.T) {
	t.Setenv(EnvContextDelta, "sometimes")
	t.Setenv(EnvStablePrefix, "")
	var warnings bytes.Buffer
	options := Options{ConfigPath: writeConfig(t, `{"contextDelta": {"enabled": true}}`), Warnings: &warnings, Language: i18n.English}
	settings, err := hubSettingsBeforeState(t.Context(), newHostMessages(), options, tailscale.Client{})
	if err != nil {
		t.Fatalf("start settings beside a bad HERRSCHER_CONTEXT_DELTA: %v", err)
	}
	if settings.contextDelta {
		t.Fatal("a bad HERRSCHER_CONTEXT_DELTA must read as off, even over an enabled key")
	}
	if out := warnings.String(); strings.Count(out, "\n") != 1 || !strings.Contains(out, `HERRSCHER_CONTEXT_DELTA is "sometimes"`) || !strings.Contains(out, "so it reads it as off") {
		t.Fatalf("warnings:\n%s\nwant one line naming the variable, the value and off", out)
	}
	facts := ignoredConfigFacts(settings.ignored)
	if len(facts) != 1 || facts[0].Key != EnvContextDelta || facts[0].Fallback != "off" {
		t.Fatalf("health facts = %+v, want the variable listed as off", facts)
	}
}

func TestHealthCarriesTheIgnoredValuesInADegradedConfigCheck(t *testing.T) {
	cfg, err := config.Load(writeConfig(t, configWithIgnoredValues))
	if err != nil {
		t.Fatal(err)
	}
	probes := configProbes(healthInputs{configIgnored: ignoredConfigFacts(cfg.Ignored)})
	if len(probes) != 1 || probes[0].Check.Name != health.ServiceConfig || len(probes[0].Check.Facts.ConfigIgnored) != 4 {
		t.Fatalf("probes = %+v, want one config check listing the four values", probes)
	}
	listed := make(map[string]health.ConfigValue)
	for _, value := range probes[0].Check.Facts.ConfigIgnored {
		listed[value.Key] = value
	}
	if compactAt := listed["compactAt"]; compactAt.Value != `"150"` || compactAt.Fallback != "unset" || compactAt.Reason == "" {
		t.Fatalf("compactAt = %+v, want it quoted with its reason and fallback", compactAt)
	}
	if deviceListen := listed["deviceListen"]; deviceListen.Fallback != "off" {
		t.Fatalf("deviceListen = %+v, want it read as off", deviceListen)
	}
	if report, _ := probes[0].Run(t.Context(), false); report.State != contracts.HealthDegraded {
		t.Fatalf("state = %v, want degraded", report.State)
	}
	if configProbes(healthInputs{}) != nil {
		t.Fatal("a config without ignored values must add no check")
	}
}

func knownFallbacks() []config.Fallback {
	return []config.Fallback{config.FallbackUnset, config.FallbackOff, config.FallbackAsk}
}

func TestEveryFallbackValueHasABranch(t *testing.T) {
	keys := make(map[messageKey]bool)
	for _, fallback := range knownFallbacks() {
		key, err := fallbackKey(fallback)
		if err != nil {
			t.Fatalf("fallbackKey(%d) error = %v", fallback, err)
		}
		if newHostMessages().text(i18n.English, key, nil) == "" {
			t.Fatalf("fallbackKey(%d) = %q renders empty", fallback, key)
		}
		keys[key] = true
	}
	if len(keys) != len(knownFallbacks()) {
		t.Fatalf("fallback values share keys: %v", keys)
	}
}

func TestAnUnhandledFallbackValueIsAVisibleError(t *testing.T) {
	unknown := config.Fallback(len(knownFallbacks()))
	if _, err := fallbackKey(unknown); !errors.Is(err, errUnknownFallback) {
		t.Fatalf("fallbackKey(%d) error = %v, want errUnknownFallback", unknown, err)
	}
	var warnings bytes.Buffer
	ignored := []config.IgnoredValue{{Key: "compactAt", Value: "150", Reason: config.ErrWrongType, Fallback: unknown}}
	err := warnIgnored(newHostMessages(), &warnings, func() i18n.Language { return i18n.English }, msgWarnConfigIgnored, ignored)
	if !errors.Is(err, errUnknownFallback) || !strings.Contains(err.Error(), "compactAt") {
		t.Fatalf("warnIgnored() error = %v, want errUnknownFallback naming the key", err)
	}
	if warnings.Len() != 0 {
		t.Fatalf("warnings:\n%s\nwant none for an unhandled fallback", warnings.String())
	}
}
