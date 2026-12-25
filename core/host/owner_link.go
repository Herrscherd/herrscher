package host

import (
	"slices"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/approval/approvalview"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func (h *hub) identified(principal authz.Principal) authz.Principal {
	h.linkDeclaredOwner(principal)
	return principal
}

func (h *hub) linkDeclaredOwner(principal authz.Principal) {
	if h.st == nil || principal.ID == "" || principal.Session != "" || principal.ID == authz.LocalPrincipal {
		return
	}
	if _, linked := h.st.PersonOf(principal.ID); linked || !h.declaresOwner(principal.ID) {
		return
	}
	if _, err := h.st.LinkIdentities(authz.LocalPersonID, []string{principal.ID}); err != nil {
		warnLiveCaused(h.messages, h.warnings, h.textLanguage(), err, clitext.WarnOwnerLinkFailed, map[string]any{clitext.ParamName: principal.ID})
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

func (h *hub) holderOf(principal authz.Principal) (authz.Holder, error) {
	if h.actsAsDeclaredOwner(principal) {
		return authz.Human(authz.RoleOwner), nil
	}
	if principal.Session != "" && h.st != nil && h.st.IsGuestSession(principal.Session) {
		return authz.Human(authz.RoleViewer), nil
	}
	assignments, err := h.assignments()
	if err != nil {
		return authz.Holder{}, err
	}
	held := authz.HolderOf(principal, assignments)
	mapped, ok, err := h.mappedRole(principal)
	if err != nil {
		return authz.Holder{}, err
	}
	if ok {
		return authz.Highest(held, mapped), nil
	}
	return held, nil
}

func (h *hub) assignments() (map[string]authz.Holder, error) {
	return assignmentsOf(h.st)
}

func heldBy(principal authz.Principal, store *state.State) (authz.Holder, error) {
	assignments, err := assignmentsOf(store)
	if err != nil {
		return authz.Holder{}, err
	}
	return authz.HolderOf(principal, assignments), nil
}

func isOwner(principal authz.Principal, store *state.State) (bool, error) {
	holder, err := heldBy(principal, store)
	return holder == authz.Human(authz.RoleOwner), err
}

func assignmentsOf(store *state.State) (map[string]authz.Holder, error) {
	if store == nil {
		return make(map[string]authz.Holder), nil
	}
	return authz.ParseAssignments(store.RoleNames())
}

func (h *hub) mappedRole(principal authz.Principal) (authz.Role, bool, error) {
	if h.st == nil || principal.ID == "" || principal.Session != "" || len(principal.Groups) == 0 {
		return authz.RoleNone, false, nil
	}
	if _, linked := h.st.PersonOf(principal.ID); linked {
		return authz.RoleNone, false, nil
	}
	mappings, err := authz.ParseMappings(h.st.RoleMappingTable())
	if err != nil {
		return authz.RoleNone, false, err
	}
	role, ok := authz.MappedRole(principal.Groups, mappings)
	return role, ok, nil
}

func (h *hub) actsAsDeclaredOwner(principal authz.Principal) bool {
	if h.st == nil || principal.ID == "" || principal.Session != "" || !h.declaresOwner(principal.ID) {
		return false
	}
	person, linked := h.st.PersonOf(principal.ID)
	return linked && person == authz.LocalPersonID
}

func (h *hub) answersPlainChoice(principal authz.Principal, args []string) bool {
	if principal.ID == "" || principal.Session != "" || principal.ID == authz.LocalPrincipal || strings.HasPrefix(principal.ID, authz.DevicePrefix) || principal.OnlyClaimed() {
		return false
	}
	path, input, ok := h.reg.Index().Resolve(args)
	return ok && isPlainChoice(path, input) && h.guestMayTalkTo(input.Get(paramName))
}

func isPlainChoice(path []string, input contracts.Input) bool {
	value := input.Get("value")
	return slices.Equal(path, []string{nsSession, verbPick}) && !approvalview.IsPick(value) && !strings.HasPrefix(value, accessPickPrefix)
}

func choiceAnsweredAsMessage(path []string, input contracts.Input) []string {
	if isPlainChoice(path, input) {
		return []string{nsSession, verbSend}
	}
	return path
}
