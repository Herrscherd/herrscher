package manager

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/internal/agent"
)

func writeRinSwitchFile(t *testing.T, h *Handler, file, value string) {
	t.Helper()
	candidate, ok := h.agents.Get("rin")
	if !ok {
		t.Fatalf("agent %q missing", "rin")
	}
	if err := os.WriteFile(filepath.Join(candidate.Home, file), []byte(value+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestAgentShowReportsEachSwitchValue(t *testing.T) {
	h, _, _, _, _, _ := newTestHandler(t, "")
	createRin(t, h)
	writeRinSwitchFile(t, h, agent.ContextDeltaFile, "on")
	writeRinSwitchFile(t, h, agent.StablePrefixFile, "maybe")
	out, err := cli.Plain(h.agentShowRun(context.Background(), args("name", "rin")))
	if err != nil {
		t.Fatalf("show: %v", err)
	}
	for _, want := range []string{"context-delta: on", "stable-prefix: invalid, maybe is neither on nor off, read as off"} {
		if !strings.Contains(out, want) {
			t.Errorf("show lacks %q:\n%s", want, out)
		}
	}
}

func TestAgentShowCapsAnOversizedSwitchValue(t *testing.T) {
	h, _, _, _, _, _ := newTestHandler(t, "")
	createRin(t, h)
	writeRinSwitchFile(t, h, agent.StablePrefixFile, strings.Repeat("x", 100000))
	out, err := cli.Plain(h.agentShowRun(context.Background(), args("name", "rin")))
	if err != nil {
		t.Fatalf("show: %v", err)
	}
	if len(out) > 4000 || !strings.Contains(out, "…") {
		t.Fatalf("show is %d bytes, want the switch value cut short", len(out))
	}
}

func TestAgentShowReportsAnAbsentSwitchAsInherited(t *testing.T) {
	h, _, _, _, _, _ := newTestHandler(t, "")
	createRin(t, h)
	out, err := cli.Plain(h.agentShowRun(context.Background(), args("name", "rin")))
	if err != nil {
		t.Fatalf("show: %v", err)
	}
	if !strings.Contains(out, "stable-prefix: inherits the daemon default") {
		t.Errorf("show lacks the inherited stable-prefix line:\n%s", out)
	}
}

func TestAgentShowJSONCarriesEachSwitchValue(t *testing.T) {
	h, _, _, _, _, _ := newTestHandler(t, "")
	createRin(t, h)
	writeRinSwitchFile(t, h, agent.StablePrefixFile, "off")
	out, err := cli.Plain(h.agentShowRun(context.Background(), contracts.Input{Args: map[string]string{"name": "rin"}, JSON: true}))
	if err != nil {
		t.Fatalf("show: %v", err)
	}
	var got struct {
		ContextDelta string `json:"contextDelta"`
		StablePrefix string `json:"stablePrefix"`
	}
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("unmarshal %q: %v", out, err)
	}
	if got.ContextDelta != "inherit" || got.StablePrefix != "off" {
		t.Fatalf("show json switches = %+v, want inherit and off", got)
	}
}

func TestAgentShowRendersOnAndOffThroughTheCatalogue(t *testing.T) {
	h, _, _, _, _, _ := newTestHandler(t, "")
	createRin(t, h)
	h.SetLanguage(i18n.French)
	writeRinSwitchFile(t, h, agent.ContextDeltaFile, "on")
	writeRinSwitchFile(t, h, agent.StablePrefixFile, "off")
	out, err := cli.Plain(h.agentShowRun(context.Background(), args("name", "rin")))
	if err != nil {
		t.Fatalf("show: %v", err)
	}
	for _, want := range []string{"context-delta : activé", "stable-prefix : désactivé"} {
		if !strings.Contains(out, want) {
			t.Errorf("French show lacks %q:\n%s", want, out)
		}
	}
}
