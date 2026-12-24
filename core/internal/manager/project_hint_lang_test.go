package manager

import (
	"errors"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/projects"
)

func TestProjectArgumentHintsReachTheCallerInFrench(t *testing.T) {
	h, _ := governedShop(t)
	h.langMu.Lock()
	h.lang = i18n.French
	h.langMu.Unlock()

	wantRole, err := h.messages.Text(i18n.French, clitext.ProjectHintRole, allowedParams(projects.Roles()))
	if err != nil {
		t.Fatal(err)
	}
	_, roleErr := h.projectRoleInput(contracts.Input{})
	invalid, ok := errors.AsType[*cli.InvalidValueError](roleErr)
	if !ok || invalid.Hint != wantRole {
		t.Fatalf("role hint = %v, want the French hint %q", roleErr, wantRole)
	}

	wantMember, err := h.messages.Text(i18n.French, clitext.ProjectHintMember, nil)
	if err != nil {
		t.Fatal(err)
	}
	_, memberErr := h.requiredInput(contracts.Input{}, memberInput, clitext.ProjectHintMember)
	invalid, ok = errors.AsType[*cli.InvalidValueError](memberErr)
	if !ok || invalid.Hint != wantMember {
		t.Fatalf("member hint = %v, want the French hint %q", memberErr, wantMember)
	}
}
