package manager

import (
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestEachProjectRoleLabelsItsOwnKey(t *testing.T) {
	want := map[state.ProjectRole]clitext.Key{
		state.ProjectRoleAdmin: clitext.ProjectRoleLabelAdmin,
		state.ProjectRoleWrite: clitext.ProjectRoleLabelWrite,
		state.ProjectRoleRead:  clitext.ProjectRoleLabelRead,
	}
	for role, key := range want {
		if got := projectRoleLabelKey(role); got != key {
			t.Errorf("role %q labels %q, want %q", role, got, key)
		}
	}
}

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
