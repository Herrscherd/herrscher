package host

import (
	"slices"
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
	if principal.Session != "" && h.st != nil && h.st.IsGuestSession(principal.Session) {
		return authz.RoleViewer
	}
	held := authz.RoleOf(principal, h.roleNames())
	if mapped, ok := h.mappedRole(principal); ok {
		return authz.Highest(held, mapped)
	}
	return held
}

func (h *hub) mappedRole(principal authz.Principal) (authz.Role, bool) {
	if h.st == nil || principal.ID == "" || principal.Session != "" || len(principal.Groups) == 0 {
		return "", false
	}
	if _, linked := h.st.PersonOf(principal.ID); linked {
		return "", false
	}
	return authz.MappedRole(principal.Groups, h.st.RoleMappingTable())
}

func (h *hub) actsAsDeclaredOwner(principal authz.Principal) bool {
	if h.st == nil || principal.ID == "" || principal.Session != "" || !h.declaresOwner(principal.ID) {
		return false
	}
	person, linked := h.st.PersonOf(principal.ID)
	return linked && person == state.LocalPersonID
}

func (h *hub) answersPlainChoice(principal authz.Principal, args []string) bool {
	if principal.ID == "" || principal.Session != "" || principal.ID == authz.LocalPrincipal || strings.HasPrefix(principal.ID, authz.DevicePrefix) || strings.HasPrefix(principal.ID, unverifiedPrefix) {
		return false
	}
	path, input, ok := h.reg.Resolve(args)
	return ok && isPlainChoice(path, input) && h.guestMayTalkTo(input.Get(paramName))
}

func isPlainChoice(path []string, input contracts.Input) bool {
	value := input.Get("value")
	return slices.Equal(path, []string{nsSession, verbPick}) && !strings.HasPrefix(value, approvalPickPrefix) && !strings.HasPrefix(value, accessPickPrefix)
}

func choiceAnsweredAsMessage(path []string, input contracts.Input) []string {
	if isPlainChoice(path, input) {
		return []string{nsSession, "send"}
	}
	return path
}
