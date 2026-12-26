package mcpregistry

import (
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/mcp"
	"github.com/Herrscherd/herrscher/core/internal/mcp/mcpweight"
)

func TestTheJournalMasksASecretStraddlingTheStderrWindow(t *testing.T) {
	const (
		journalSecret  = "Zq7Wk3pLm9Rt2Vx8Hn4Bc6Dy1Fg5Js0"
		lastLinePrefix = "\nlast "
		fragmentSize   = 4
	)
	window := strings.Repeat("y", mcpweight.StderrTailBytes-len(lastLinePrefix)-len(journalSecret)) + lastLinePrefix + journalSecret
	var stored mcp.Record
	recordProbe(&stored, mcpweight.Result{Stderr: window}, map[string]string{"TOKEN": journalSecret})
	if want := "last " + maskedValue; stored.Journal != want {
		t.Fatalf("the journal = %q, want %q", stored.Journal, want)
	}
	for start := 0; start+fragmentSize <= len(journalSecret); start++ {
		if fragment := journalSecret[start : start+fragmentSize]; strings.Contains(stored.Journal, fragment) {
			t.Fatalf("the journal keeps %q of the secret", fragment)
		}
	}
}

func TestRecordProbeStoresTheDescriptionOfAMeasuredServerOnly(t *testing.T) {
	var stored mcp.Record
	recordProbe(&stored, mcpweight.Result{Measured: true, Description: "Reads notes."}, nil)
	if stored.Description != "Reads notes." {
		t.Fatalf("Description = %q, want the measured description", stored.Description)
	}
	recordProbe(&stored, mcpweight.Result{Cause: mcpweight.CauseProtocol}, nil)
	if stored.Description != "" {
		t.Fatalf("Description = %q after a failed probe, want empty", stored.Description)
	}
}
