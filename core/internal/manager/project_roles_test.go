package manager

import (
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestEveryProjectRoleNamesItselfInBothLanguages(t *testing.T) {
	h, _, _, _, _, _ := newTestHandler(t, "category")
	for _, role := range state.ProjectRoles() {
		key := projectRoleLabelKey(role)
		if key == "" {
			t.Errorf("role %q has no label key", role)
			continue
		}
		for _, lang := range []i18n.Language{i18n.English, i18n.French} {
			if _, err := h.messages.Text(lang, key, nil); err != nil {
				t.Errorf("role %q in %v: %v", role, lang, err)
			}
		}
	}
}
