package manager

import (
	"regexp"
	"strings"
	"testing"
)

var catalogKeyShape = regexp.MustCompile(`^[a-z]+(\.[a-z_]+)+$`)

func TestSentinelsReadAsEnglishSentences(t *testing.T) {
	sentinels := []error{
		ErrCloneUnsupported, ErrConflictingChannel, ErrConflictingPlacement,
		ErrMissingName, ErrMissingTo,
		ErrNoHostRegistered, ErrSessionLimit,
		ErrSessionCloseUnsaved,
	}
	for _, sentinel := range sentinels {
		text := sentinel.Error()
		if catalogKeyShape.MatchString(text) || !strings.Contains(text, " ") {
			t.Errorf("sentinel reads as a catalog key, not a sentence: %q", text)
		}
	}
}
