package host

import (
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func (h *hub) linkDeclaredOwner(principal authz.Principal) {
	if h.st == nil || principal.ID == "" || principal.Session != "" || principal.ID == authz.LocalPrincipal {
		return
	}
	if _, linked := h.st.PersonOf(principal.ID); linked || !h.declaresOwner(principal.ID) {
		return
	}
	if _, err := h.st.LinkIdentities(state.LocalPersonID, []string{principal.ID}); err != nil {
		warnLive(h.messages, h.warnings, h.textLanguage(), "warn.owner_link_failed", map[string]any{nameParam: principal.ID, detailParam: err.Error()})
	}
}

func (h *hub) declaresOwner(identity string) bool {
	for _, gateway := range h.gws {
		if gateway.Gateway != nil && contracts.OwnerIdentityOf(gateway.Gateway) == identity {
			return true
		}
	}
	return false
}

func (h *hub) roleOf(principal authz.Principal) authz.Role {
	if h.actsAsDeclaredOwner(principal) {
		return authz.RoleOwner
	}
	return authz.RoleOf(principal, h.roleNames())
}

func (h *hub) actsAsDeclaredOwner(principal authz.Principal) bool {
	if h.st == nil || principal.ID == "" || principal.Session != "" || !h.declaresOwner(principal.ID) {
		return false
	}
	person, linked := h.st.PersonOf(principal.ID)
	return linked && person == state.LocalPersonID
}

func (h *hub) answersPlainChoice(principal authz.Principal, args []string) bool {
	if principal.ID == "" || principal.Session != "" || principal.ID == authz.LocalPrincipal || strings.HasPrefix(principal.ID, authz.DevicePrefix) {
		return false
	}
	path, input, ok := h.reg.Resolve(args)
	if !ok || len(path) != 2 || path[0] != nsSession || path[1] != "pick" {
		return false
	}
	return !strings.HasPrefix(input.Get("value"), approvalPickPrefix)
}
