package health_test

import (
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/health"
)

func drivesSnapshot(facts health.Drives) health.Snapshot {
	return health.Snapshot{Checks: []health.Check{{
		Group:  health.GroupCore,
		Name:   health.ServiceDrives,
		Report: contracts.ProbeReport{State: contracts.HealthOK},
		Facts:  health.Facts{Drives: &facts},
	}}}
}

func TestDrivesFactsSurviveTheWireWithTheirVersionAndCount(t *testing.T) {
	raw, err := health.Encode(drivesSnapshot(health.Drives{Rclone: "rclone v1.66.0", Count: 3}))
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := health.Decode(raw)
	if err != nil {
		t.Fatal(err)
	}
	if got := decoded.Checks[0].Facts.Drives; got == nil || got.Rclone != "rclone v1.66.0" || got.Count != 3 || got.Command != "" {
		t.Fatalf("decoded drives facts = %+v, from %s", got, raw)
	}
}

func TestDrivesFactsSurviveTheWireWithTheCommandThatDidNotRun(t *testing.T) {
	raw, err := health.Encode(drivesSnapshot(health.Drives{Command: "rclone", Count: 0}))
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := health.Decode(raw)
	if err != nil {
		t.Fatal(err)
	}
	if got := decoded.Checks[0].Facts.Drives; got == nil || got.Rclone != "" || got.Command != "rclone" {
		t.Fatalf("decoded drives facts = %+v, from %s", got, raw)
	}
}

func TestDrivesFactsShowTheRcloneVersionAndTheCount(t *testing.T) {
	out := tableOf(t, drivesSnapshot(health.Drives{Rclone: "rclone v1.66.0", Count: 3}))
	if !strings.Contains(out, "rclone v1.66.0, drives: 3") {
		t.Fatalf("table:\n%s\nwant the rclone version and the drive count", out)
	}
}

func TestDrivesFactsNameTheCommandThatDidNotRun(t *testing.T) {
	out := tableOf(t, drivesSnapshot(health.Drives{Command: "rclone", Count: 0}))
	if !strings.Contains(out, "rclone does not run, drives: 0") || !strings.Contains(out, "HERRSCHER_RCLONE") {
		t.Fatalf("table:\n%s\nwant the command that did not run and how to fix it", out)
	}
}
