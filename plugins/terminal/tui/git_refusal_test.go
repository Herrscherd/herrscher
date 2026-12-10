package tui

import (
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/gitenv"
)

func TestDiffPathReasonTranslatesAGitRefusal(t *testing.T) {
	refusal := gitenv.UnknownVerbError{Verb: "lfs"}
	err := commandFailure(toolGit, "status", "", refusal)
	english := localizedReason(testTranslator(), err)
	if !strings.Contains(english, refusal.Error()) {
		t.Fatalf("english reason = %q, want the refusal text", english)
	}
	french := localizedReason(testTranslator().in(i18n.French), err)
	if strings.Contains(french, refusal.Error()) {
		t.Fatalf("french reason = %q, still carries the english refusal", french)
	}
	if !strings.Contains(french, "refusé") {
		t.Fatalf("french reason = %q, want the localised refusal", french)
	}
}
