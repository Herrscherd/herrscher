package agentcmd_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/internal/agent"
)

func TestAgentListSaysWhenThereIsNoAgent(t *testing.T) {
	if text := newDesk(t).must(t, "agent", "list"); !strings.Contains(text, "No agents") {
		t.Fatalf("empty list = %q", text)
	}
}

func TestAgentListCarriesTheProfile(t *testing.T) {
	opened := newDesk(t)
	opened.must(t, "agent", "create", "--name", rin, "--soul", "PERSONA", "--backend", "cedar", "--tags", "role:scripter luau")
	opened.set(t, "description", "Relecteur")
	opened.must(t, "agent", "set-default", "--name", rin)
	rows := opened.listed(t)
	if len(rows) != 1 {
		t.Fatalf("rows = %+v, want one", rows)
	}
	got := rows[0]
	if got.Name != rin || got.Backend != "cedar" || got.Soul != "PERSONA" || got.Description != "Relecteur" || !got.Default || got.AccountFallback != "inherit" {
		t.Fatalf("row = %+v, want rin with its persona, description and default mark", got)
	}
	if !slices.Contains(got.Tags, "role:scripter") {
		t.Fatalf("tags = %v, want role:scripter among them", got.Tags)
	}
}

func TestAgentListKeepsTheOtherAgentsWhenOnePersonaCannotBeRead(t *testing.T) {
	opened := deskWithRin(t)
	opened.must(t, "agent", "create", "--name", "zoe", "--soul", "persona")
	soulPath := filepath.Join(opened.store.Root(), "zoe", "SOUL.md")
	if err := os.Remove(soulPath); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(soulPath, 0o755); err != nil {
		t.Fatal(err)
	}
	rows := opened.listed(t)
	if len(rows) != 2 || rows[0].SoulError != "" || rows[0].Soul != "persona" || rows[1].SoulError == "" {
		t.Fatalf("rows = %+v, want rin readable and zoe with a reason", rows)
	}
}

func TestAgentShowRefusesAnUnknownAgent(t *testing.T) {
	requireCode(t, newDesk(t).refused(t, "agent", "show", "--name", "ghost"), contracts.CodeAgentNotFound)
}

func TestAgentShowListsNoStaleSessionsAsAnEmptyList(t *testing.T) {
	opened := deskWithRin(t, stoppedGateway)
	var shown struct {
		SoulSessions []agent.SoulSession `json:"soulSessions"`
	}
	if err := json.Unmarshal([]byte(opened.must(t, "agent", "show", "--name", rin, "--json")), &shown); err != nil {
		t.Fatal(err)
	}
	if shown.SoulSessions == nil || len(shown.SoulSessions) != 0 {
		t.Fatalf("soulSessions = %#v, want an empty list", shown.SoulSessions)
	}
}

func TestAgentShowReportsVoiceAndBots(t *testing.T) {
	opened := deskWithRin(t, stoppedGateway)
	opened.must(t, "agent", "set-reply", rin, "channels", "chat:111")
	requireLines(t, opened.must(t, "agent", "show", "--name", rin), "reply: channels", "channels: chat:111", "bot token on chat: not set", "bot token on other: set")
	if got := opened.shown(t, rin).Tokens; got[runningGateway] || !got[stoppedGateway] {
		t.Fatalf("tokens = %v, want only the one of the stopped gateway", got)
	}
}

func TestAgentShowReportsEachSwitch(t *testing.T) {
	opened := deskWithRin(t)
	requireLines(t, opened.must(t, "agent", "show", "--name", rin), "stable-prefix: inherits the daemon default")
	opened.writeSwitch(t, agent.ContextDeltaFile, "on")
	opened.writeSwitch(t, agent.StablePrefixFile, "maybe")
	requireLines(t, opened.must(t, "agent", "show", "--name", rin), "context-delta: on", "stable-prefix: invalid, maybe is neither on nor off, read as off")
	if got := opened.shown(t, rin); got.ContextDelta != "on" || got.StablePrefix != "invalid" {
		t.Fatalf("switches = %q and %q, want on and invalid", got.ContextDelta, got.StablePrefix)
	}
}

func TestAgentShowSpeaksTheLanguageOfTheOperator(t *testing.T) {
	opened := deskWithRin(t)
	opened.lang = i18n.French
	opened.writeSwitch(t, agent.ContextDeltaFile, "on")
	opened.writeSwitch(t, agent.StablePrefixFile, "off")
	requireLines(t, opened.must(t, "agent", "show", "--name", rin), "context-delta : activé", "stable-prefix : désactivé")
}

func TestAgentShowCutsAnOversizedSwitchValue(t *testing.T) {
	opened := deskWithRin(t)
	opened.writeSwitch(t, agent.StablePrefixFile, strings.Repeat("x", 100000))
	if text := opened.must(t, "agent", "show", "--name", rin); len(text) > 4000 || !strings.Contains(text, "…") {
		t.Fatalf("show is %d bytes, want the switch value cut short", len(text))
	}
}

func (d *desk) writeSwitch(t *testing.T, file, value string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(d.store.Root(), rin, file), []byte(value+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
}

func requireLines(t *testing.T, text string, wanted ...string) {
	t.Helper()
	for _, want := range wanted {
		if !strings.Contains(text, want) {
			t.Errorf("the answer lacks %q:\n%s", want, text)
		}
	}
}
