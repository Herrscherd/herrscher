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

type rollbackRefresher struct{}

func (rollbackRefresher) ChangeMCPUse(context.Context, func() error) error {
	return &manager.MCPRollbackError{
		Cause:    &manager.MCPRefreshError{Session: "s1", Err: &agent.HandEditedError{Path: ".claude/settings.json"}},
		Rollback: io.ErrUnexpectedEOF,
	}
}

func TestChangeUseSaysWhenThePreviousSetCouldNotBePutBack(t *testing.T) {
	registry := func(lang i18n.Language) mcpRegistry {
		return mcpRegistry{cliMessages: clitext.NewMessages(), lang: func() i18n.Language { return lang }, refresher: rollbackRefresher{}}
	}
	fr := registry(i18n.French).changeUse(t.Context(), "alpha", true, func(bool) error { return nil }).Error()
	for _, want := range []string{"n'a pas pu être réinstallé", ".claude/settings.json", "La réinstallation a aussi échoué", "unexpected EOF", "désactive puis réactive"} {
		if !strings.Contains(fr, want) {
			t.Fatalf("French rollback message %q lacks %q", fr, want)
		}
	}
	en := registry(i18n.English).changeUse(t.Context(), "alpha", true, func(bool) error { return nil }).Error()
	for _, want := range []string{"could not be put back", ".claude/settings.json", "Putting it back failed too", "unexpected EOF", "turn off and on again"} {
		if !strings.Contains(en, want) {
			t.Fatalf("English rollback message %q lacks %q", en, want)
		}
	}
}
