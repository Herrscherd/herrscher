package manager

import (
	"fmt"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/internal/agent"
)

func TestApprovalsHookSymlinkIsLocalized(t *testing.T) {
	h, _, _, _, _, _ := newTestHandler(t, "category")
	err := fmt.Errorf("materialize: %w", &agent.SymlinkedFileError{Path: "/wt/.claude/settings.local.json"})
	cases := []struct {
		name string
		lang i18n.Language
		want string
	}{
		{"english", i18n.English, "refusing to write /wt/.claude/settings.local.json: it is a symbolic link"},
		{"french", i18n.French, "refus d'écrire /wt/.claude/settings.local.json : c'est un lien symbolique"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := h.hookFailedNote(tc.lang, "alpha", err)
			if !strings.Contains(got, tc.want) {
				t.Fatalf("note misses %q:\n%s", tc.want, got)
			}
			if strings.Contains(got, "symbolic link, refusing") {
				t.Fatalf("note kept the raw English error:\n%s", got)
			}
		})
	}
}
