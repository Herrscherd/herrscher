package main

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/declaration"
)

func TestDeclarationErrorIsLocalizedAtStartup(t *testing.T) {
	cause := errors.New("hooks shape refused")
	err := fmt.Errorf("wrapped: %w", &declaration.Error{Backend: "banyan", Err: cause})
	messages := clitext.NewMessages()

	fr := localizeDeclarationError(messages, i18n.French, err)
	for _, want := range []string{"banyan", "hooks shape refused", "invalide"} {
		if !strings.Contains(fr, want) {
			t.Fatalf("french text %q lacks %q", fr, want)
		}
	}
	en := localizeDeclarationError(messages, i18n.English, err)
	if !strings.Contains(en, "declaration is invalid") || !strings.Contains(en, "banyan") {
		t.Fatalf("english text %q", en)
	}
	if fr == en {
		t.Fatalf("french and english texts are the same: %q", fr)
	}
}

func TestDeclarationErrorFallsBackToItsOwnMessage(t *testing.T) {
	err := errors.New("plain failure")
	if got := localizeDeclarationError(clitext.NewMessages(), i18n.French, err); got != "plain failure" {
		t.Fatalf("got %q", got)
	}
}

func TestARefusedStartBlocksTheToolCallOfAnApprovalHook(t *testing.T) {
	if got := refusalExit([]string{"approve", "hook", "--rtk"}); got != exitToolCallBlocked {
		t.Fatalf("approval hook exit = %d, want %d: any other status lets the call run", got, exitToolCallBlocked)
	}
	if got := refusalExit([]string{"approve", "list"}); got != 1 {
		t.Fatalf("approve list exit = %d, want 1", got)
	}
}
