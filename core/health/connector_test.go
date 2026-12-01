package health_test

import (
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/health"
)

func connectorSnapshot(facts health.Connector) health.Snapshot {
	return health.Snapshot{Checks: []health.Check{{
		Group:  health.GroupCore,
		Name:   facts.Name,
		Report: contracts.ProbeReport{State: contracts.HealthOK},
		Facts:  health.Facts{Connector: &facts},
	}}}
}

func TestConnectorFactsSurviveTheWire(t *testing.T) {
	facts := health.Connector{Name: "drives", Version: "rclone v1.66.0", Command: "rclone", Remedy: "plugin.remedy", Count: 3}
	raw, err := health.Encode(connectorSnapshot(facts))
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := health.Decode(raw)
	if err != nil {
		t.Fatal(err)
	}
	if got := decoded.Checks[0].Facts.Connector; got == nil || *got != facts {
		t.Fatalf("decoded connector facts = %+v, from %s", got, raw)
	}
}

func TestConnectorFactsShowTheVersionAndTheCount(t *testing.T) {
	out := tableOf(t, connectorSnapshot(health.Connector{Name: "drives", Version: "rclone v1.66.0", Command: "rclone", Count: 3}))
	if !strings.Contains(out, "rclone v1.66.0, drives: 3") {
		t.Fatalf("table:\n%s\nwant the version and the count", out)
	}
}

func TestConnectorFactsNameTheCommandThatDidNotRun(t *testing.T) {
	out := tableOf(t, connectorSnapshot(health.Connector{Name: "drives", Command: "rclone", Count: 0}))
	if !strings.Contains(out, "rclone does not run, drives: 0") {
		t.Fatalf("table:\n%s\nwant the command that did not run", out)
	}
}
