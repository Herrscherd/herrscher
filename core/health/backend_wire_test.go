package health_test

import (
	"slices"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/health"
)

func TestBackendFactsSurviveTheWire(t *testing.T) {
	off := false
	facts := health.Backend{
		CLI:     &health.CLI{Command: "cedar", Path: "/usr/bin/cedar", Origin: health.CLIFromEnv, Version: "1.4.2", Install: []string{"npm", "install", "-g", "cedar"}},
		Enabled: &off,
		Login:   health.LoginSignedOut,
	}
	snapshot := health.Snapshot{Checks: []health.Check{{
		Group:  health.GroupBackends,
		Name:   "cedar",
		Report: contracts.ProbeReport{State: contracts.HealthOff},
		Facts:  health.Facts{Backend: &facts},
	}}}
	raw, err := health.Encode(snapshot)
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := health.Decode(raw)
	if err != nil {
		t.Fatal(err)
	}
	got := decoded.Checks[0].Facts.Backend
	if got == nil || got.CLI == nil || got.Enabled == nil || *got.Enabled || got.Login != facts.Login {
		t.Fatalf("decoded backend facts = %+v, from %s", got, raw)
	}
	if got.CLI.Command != facts.CLI.Command || got.CLI.Path != facts.CLI.Path || got.CLI.Origin != facts.CLI.Origin || got.CLI.Version != facts.CLI.Version || !slices.Equal(got.CLI.Install, facts.CLI.Install) {
		t.Fatalf("decoded cli facts = %+v, from %s", got.CLI, raw)
	}
}

func TestTheInstallCommandIsAbsentWhenNoneIsDeclared(t *testing.T) {
	snapshot := health.Snapshot{Checks: []health.Check{{
		Group:  health.GroupBackends,
		Name:   "cedar",
		Report: contracts.ProbeReport{State: contracts.HealthOK},
		Facts:  health.Facts{Backend: &health.Backend{CLI: &health.CLI{Command: "cedar", Origin: health.CLIFromDefault}}},
	}}}
	raw, err := health.Encode(snapshot)
	if err != nil {
		t.Fatal(err)
	}
	if got := string(raw); strings.Contains(got, `"install"`) || strings.Contains(got, `"version"`) {
		t.Fatalf("an undeclared install or an empty version was written: %s", raw)
	}
}

func TestTheConfiguredLanguageSurvivesTheWire(t *testing.T) {
	for _, setting := range []string{"auto", "fr", "en"} {
		raw, err := health.Encode(health.Snapshot{Language: setting})
		if err != nil {
			t.Fatal(err)
		}
		decoded, err := health.Decode(raw)
		if err != nil {
			t.Fatal(err)
		}
		if decoded.Language != setting {
			t.Fatalf("language %q decoded as %q, from %s", setting, decoded.Language, raw)
		}
	}
}

func TestAnUnknownLanguageStaysAbsentFromTheWire(t *testing.T) {
	raw, err := health.Encode(health.Snapshot{})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), `"language"`) {
		t.Fatalf("an unknown language was written: %s", raw)
	}
}

func TestUnknownBackendFactsStayAbsentFromTheWire(t *testing.T) {
	snapshot := health.Snapshot{Checks: []health.Check{{
		Group:  health.GroupBackends,
		Name:   "cedar",
		Report: contracts.ProbeReport{State: contracts.HealthUnknown},
		Facts:  health.Facts{Backend: &health.Backend{}},
	}}}
	raw, err := health.Encode(snapshot)
	if err != nil {
		t.Fatal(err)
	}
	if got := string(raw); strings.Contains(got, `"enabled"`) || strings.Contains(got, `"login"`) || strings.Contains(got, `"cli"`) {
		t.Fatalf("unknown backend facts were written: %s", raw)
	}
}
