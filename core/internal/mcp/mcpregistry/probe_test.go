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
	recordProbe(&stored, mcpweight.Result{Stderr: window}, []string{journalSecret})
	if want := "last " + maskedValue; stored.Journal != want {
		t.Fatalf("the journal = %q, want %q", stored.Journal, want)
	}
	for start := 0; start+fragmentSize <= len(journalSecret); start++ {
		if fragment := journalSecret[start : start+fragmentSize]; strings.Contains(stored.Journal, fragment) {
			t.Fatalf("the journal keeps %q of the secret", fragment)
		}
	}
}

func TestRecordProbeKeepsTheLastMeasureAfterAFailure(t *testing.T) {
	var stored mcp.Record
	recordProbe(&stored, mcpweight.Result{Measured: true, Description: "Reads notes.", Title: "Notes", Icon: "<svg/>", ToolInfos: []mcp.ToolInfo{{Name: "read"}}}, nil)
	recordProbe(&stored, mcpweight.Result{Cause: mcpweight.CauseProtocol}, nil)
	if stored.Description != "Reads notes." || stored.Display == nil || stored.Display.Name != "Notes" || len(stored.Tools) != 1 || stored.Weight != nil && stored.Weight.Tools != 0 {
		t.Fatalf("a failed probe dropped the last measure: %+v", stored)
	}
}

func TestRecordProbeReplacesEveryMeasureOfAServer(t *testing.T) {
	var stored mcp.Record
	recordProbe(&stored, mcpweight.Result{Measured: true, Description: "Old.", Title: "Old", ToolInfos: []mcp.ToolInfo{{Name: "old"}}}, nil)
	recordProbe(&stored, mcpweight.Result{Measured: true}, nil)
	if stored.Description != "" || stored.Display != nil || stored.Tools != nil {
		t.Fatalf("a new measure kept the old fields: %+v", stored)
	}
}

func TestRecordProbeMasksTheSecretsInEveryText(t *testing.T) {
	const secret = "Zq7Wk3pLm9Rt2Vx8"
	result := mcpweight.Result{
		Measured:    true,
		Title:       "Title " + secret,
		Description: "Desc " + secret,
		ToolInfos:   []mcp.ToolInfo{{Name: "read", Description: "tool " + secret}},
	}
	var stored mcp.Record
	recordProbe(&stored, result, []string{secret})
	for _, text := range []string{stored.Description, stored.Display.Name, stored.Tools[0].Description} {
		if strings.Contains(text, secret) || !strings.Contains(text, maskedValue) {
			t.Fatalf("a text keeps the secret: %q", text)
		}
	}
}

func TestRecordProbeCleansAndCutsEveryText(t *testing.T) {
	long := "a\tb " + strings.Repeat("é", mcpweight.MaxTextRunes+30)
	var stored mcp.Record
	recordProbe(&stored, mcpweight.Result{Measured: true, Description: long}, nil)
	if runes := []rune(stored.Description); len(runes) != mcpweight.MaxTextRunes || strings.ContainsRune(stored.Description, '\t') {
		t.Fatalf("Description = %d runes, want a clean text cut to %d", len(runes), mcpweight.MaxTextRunes)
	}
}

func TestRecordProbeOmitsAnEmptyDisplay(t *testing.T) {
	var stored mcp.Record
	recordProbe(&stored, mcpweight.Result{Measured: true}, nil)
	if stored.Display != nil {
		t.Fatalf("Display = %+v, want nil when the server carries nothing", stored.Display)
	}
}

func TestTheSecretsOfAServerCoverItsEnvironmentAndItsHeaders(t *testing.T) {
	secrets := secretsOf(mcp.Server{
		Env:     map[string]string{"TOKEN": "env-secret"},
		Headers: map[string]string{"Authorization": "Bearer oauth-secret", "X-Key": "header-secret"},
	})
	for _, secret := range []string{"env-secret", "oauth-secret", "header-secret"} {
		if masked := maskValues("says "+secret, secrets); masked != "says "+maskedValue {
			t.Errorf("maskValues(%q) = %q", secret, masked)
		}
	}
}

func TestASecretHoldingAnotherIsMaskedWhole(t *testing.T) {
	for _, secrets := range [][]string{{"abc", "abcdef"}, {"abcdef", "abc"}} {
		if masked := maskValues("key abcdef", secrets); masked != "key "+maskedValue {
			t.Errorf("maskValues with %q = %q", secrets, masked)
		}
	}
}
