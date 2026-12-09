package host

import (
	"context"
	"io"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/manager"
)

type driftRefresher struct{}

type rollbackRefresher struct{}

func (rollbackRefresher) ChangeMCPUse(context.Context, func() error) error {
	return &manager.MCPRollbackError{
		Cause:    &manager.MCPRefreshError{Session: "s1", Err: &agent.SettingsDriftError{Path: ".claude/settings.json", Keys: []string{"permissions.defaultMode"}}},
		Rollback: io.ErrUnexpectedEOF,
	}
}

func (driftRefresher) ChangeMCPUse(context.Context, func() error) error {
	return &manager.MCPRefreshError{Session: "s1", Err: &agent.SettingsDriftError{Path: ".claude/settings.json", Keys: []string{"permissions.defaultMode"}}}
}

func driftRegistry(lang i18n.Language) mcpRegistry {
	return mcpRegistry{cliMessages: clitext.NewMessages(), lang: func() i18n.Language { return lang }, refresher: driftRefresher{}}
}

func TestChangeUseSaysADriftInTheOperatorLanguage(t *testing.T) {
	err := driftRegistry(i18n.French).changeUse(t.Context(), "alpha", true, func(bool) error { return nil })
	msg := err.Error()
	for _, want := range []string{"s1", ".claude/settings.json", "permissions.defaultMode", "le changement est annulé", "remettez la valeur qu'Herrscher a écrite", "retirez cette clé à la main", "relancez la commande"} {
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

func TestChangeUseSaysWhenThePreviousSetCouldNotBePutBack(t *testing.T) {
	registry := func(lang i18n.Language) mcpRegistry {
		return mcpRegistry{cliMessages: clitext.NewMessages(), lang: func() i18n.Language { return lang }, refresher: rollbackRefresher{}}
	}
	fr := registry(i18n.French).changeUse(t.Context(), "alpha", true, func(bool) error { return nil }).Error()
	for _, want := range []string{"n'a pas pu être réinstallé", "permissions.defaultMode", "La réinstallation a aussi échoué", "unexpected EOF", "désactive puis réactive"} {
		if !strings.Contains(fr, want) {
			t.Fatalf("French rollback message %q lacks %q", fr, want)
		}
	}
	en := registry(i18n.English).changeUse(t.Context(), "alpha", true, func(bool) error { return nil }).Error()
	for _, want := range []string{"could not be put back", "permissions.defaultMode", "Putting it back failed too", "unexpected EOF", "turn off and on again"} {
		if !strings.Contains(en, want) {
			t.Fatalf("English rollback message %q lacks %q", en, want)
		}
	}
}
