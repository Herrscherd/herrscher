//go:build !windows

package main

import (
	"os"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/drives"
	"github.com/Herrscherd/herrscher/core/drives/drivestest"
	"github.com/Herrscherd/herrscher/core/host"
)

func TestAProtonDriveSignsInWithoutThePasswordOrTheCodeInArgv(t *testing.T) {
	fake := drivestest.Install(t)
	t.Setenv("HERRSCHER_RCLONE", fake.Command)
	stateDir := t.TempDir()
	t.Setenv("HERRSCHER_STATE_DIR", stateDir)
	t.Setenv("PROTON_PASSWORD", "hunter2")
	t.Setenv("PROTON_CODE", "246810")
	fake.Put(t, "pd", "notes.md", "x")

	err := runDriveAdd(t.Context(), testMessages(), []string{"pd", "--kind", "proton", "--username", "alice", "--secret-env", "PROTON_PASSWORD", "--code-env", "PROTON_CODE"})
	if err != nil {
		t.Fatalf("drive add: %v", err)
	}

	runs := fake.Runs(t)
	for _, line := range runs {
		if !strings.HasPrefix(line, "RCLONE_") && (strings.Contains(line, "hunter2") || strings.Contains(line, "246810")) {
			t.Fatalf("a secret reached argv: %q", line)
		}
	}
	joined := strings.Join(runs, "\n")
	for _, want := range []string{
		"config create pd protondrive username=alice",
		"RCLONE_CONFIG_PD_PASSWORD=" + drivestest.Obscured("hunter2"),
		"RCLONE_CONFIG_PD_2FA=246810",
	} {
		if !strings.Contains(joined, want) {
			t.Fatalf("runs = %q, want %q", runs, want)
		}
	}
	catalog := drives.Open(host.DrivesDir(host.DefaultStatePath()))
	drive, err := catalog.Find("pd")
	if err != nil || drive.Kind != drives.KindProton || len(drive.Settings) != 0 {
		t.Fatalf("Find(pd) = %+v, %v, want a proton drive with no setting of its own", drive, err)
	}
	config, err := os.ReadFile(catalog.RcloneConfig())
	if err != nil || strings.Contains(string(config), "hunter2") || strings.Contains(string(config), "246810") {
		t.Fatalf("herrscher's rclone configuration = %q, %v, want neither the password nor the code", config, err)
	}
}
