package host

import (
	"context"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/manager"
)

type driftRefresher struct{}

func (driftRefresher) ChangeMCPUse(context.Context, func() error) error {
	return &manager.MCPRefreshError{Session: "s1", Err: &agent.SettingsDriftError{Path: ".claude/settings.json", Keys: []string{"permissions.defaultMode"}}}
}

func driftRegistry(lang i18n.Language) mcpRegistry {
	return mcpRegistry{cliMessages: clitext.NewMessages(), lang: func() i18n.Language { return lang }, refresher: driftRefresher{}}
}

func TestChangeUseSaysADriftInTheOperatorLanguage(t *testing.T) {
	err := driftRegistry(i18n.French).changeUse(t.Context(), "alpha", true, func(bool) error { return nil })
	msg := err.Error()
	for _, want := range []string{"s1", ".claude/settings.json", "permissions.defaultMode", "le changement est annulé", "remets la valeur qu'Herrscher a écrite", "retire cette clé à la main", "relance la commande"} {
		if !strings.Contains(msg, want) {
			t.Fatalf("French message %q lacks %q", msg, want)
		}
	}
	if strings.Contains(msg, "since Herrscher wrote it") {
		t.Fatalf("the English cause leaked into the French message: %q", msg)
	}
}

func TestChangeUseSaysADriftInEnglish(t *testing.T) {
	err := driftRegistry(i18n.English).changeUse(t.Context(), "alpha", true, func(bool) error { return nil })
	msg := err.Error()
	for _, want := range []string{"the change was cancelled", "the previous MCP servers were put back", "put back the value Herrscher wrote", "remove that key by hand", "run the command again"} {
		if !strings.Contains(msg, want) {
			t.Fatalf("English message %q lacks %q", msg, want)
		}
	}
}
