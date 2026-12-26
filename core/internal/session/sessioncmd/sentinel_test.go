package sessioncmd

import (
	"regexp"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/session/lifecycle"
)

var catalogKeyShape = regexp.MustCompile(`^[a-z]+(\.[a-z_]+)+$`)

func TestSentinelsReadAsEnglishSentences(t *testing.T) {
	sentinels := []error{
		errMissingName, errMissingTo,
		lifecycle.ErrSessionLimit,
		lifecycle.ErrCloseUnsaved,
	}
	for _, sentinel := range sentinels {
		text := sentinel.Error()
		if catalogKeyShape.MatchString(text) || !strings.Contains(text, " ") {
			t.Errorf("sentinel reads as a catalog key, not a sentence: %q", text)
		}
	}
}
