package main

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/declaration"
	"github.com/Herrscherd/herrscher/core/clitext"
)

func TestDeclarationErrorIsLocalizedAtStartup(t *testing.T) {
	cause := errors.New("hooks shape refused")
	err := fmt.Errorf("wrapped: %w", &declaration.DeclarationError{Backend: "claude", Err: cause})
	messages := clitext.NewMessages()

	fr := localizeDeclarationError(messages, i18n.French, err)
	for _, want := range []string{"claude", "hooks shape refused", "invalide"} {
		if !strings.Contains(fr, want) {
			t.Fatalf("french text %q lacks %q", fr, want)
		}
	}
	en := localizeDeclarationError(messages, i18n.English, err)
	if !strings.Contains(en, "declaration is invalid") || !strings.Contains(en, "claude") {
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
