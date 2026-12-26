package health_test

import (
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/health"
)

func TestBackendFactsSurviveTheWire(t *testing.T) {
	off := false
	facts := health.Backend{
		CLI:     &health.CLI{Command: "cedar", Path: "/usr/bin/cedar", Origin: health.CLIFromEnv},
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
	if got == nil || got.CLI == nil || *got.CLI != *facts.CLI || got.Enabled == nil || *got.Enabled || got.Login != facts.Login {
		t.Fatalf("decoded backend facts = %+v, from %s", got, raw)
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
