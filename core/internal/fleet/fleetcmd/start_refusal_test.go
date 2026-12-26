package fleetcmd

import (
	"errors"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/fleet"
)

func startPhrase(t *testing.T, failure *fleet.StartError, lang i18n.Language) string {
	t.Helper()
	messages := clitext.NewMessages()
	refusal, ok := errors.AsType[*clitext.RefusalError](startRefusal(messages, failure))
	if !ok {
		t.Fatalf("startRefusal of %v is not a refusal", failure)
	}
	return refusal.Phrase(messages, lang)
}

func TestAFailedStartIsRefusedWithItsExitCodeAndOutputInFrench(t *testing.T) {
	text := startPhrase(t, &fleet.StartError{Program: "wake", Exited: true, Code: 3, Output: "boom"}, i18n.French)
	if !strings.Contains(text, "code 3") || !strings.Contains(text, "boom") || !strings.Contains(text, "la commande de ") {
		t.Fatalf("phrase = %q, want the French exit code and output", text)
	}
}

func TestASilentFailedStartIsRefusedWithItsExitCodeOnly(t *testing.T) {
	text := startPhrase(t, &fleet.StartError{Program: "wake", Exited: true, Code: 3}, i18n.English)
	if text != "the start command exited with code 3" {
		t.Fatalf("phrase = %q, want the exit code alone", text)
	}
}

func TestAProgramThatDoesNotStartIsRefusedByItsName(t *testing.T) {
	text := startPhrase(t, &fleet.StartError{Program: "wake"}, i18n.French)
	if text != "le programme wake ne se lance pas" {
		t.Fatalf("phrase = %q, want the program that does not start", text)
	}
}
