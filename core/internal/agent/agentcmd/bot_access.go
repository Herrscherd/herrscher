package agentcmd

import (
	"cmp"
	"log/slog"
	"slices"
	"strings"

	"github.com/Herrscherd/herrscher-contracts/gateway"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
)

type botShowApprover struct {
	Name  string `json:"name"`
	Scope string `json:"scope"`
}

func (c commands) fillApprovers(view *botShowView) {
	if c.BotApprovers == nil {
		return
	}
	approvers, err := c.BotApprovers()
	if err != nil {
		slog.Warn("bot approvers not read", "err", err)
		return
	}
	view.Access.Approvers = c.approverViews(approvers)
}

func (c commands) approverViews(approvers []authz.Approver) []botShowApprover {
	ordered := slices.Clone(approvers)
	slices.SortFunc(ordered, approverOrder)
	views := make([]botShowApprover, 0, len(ordered))
	for index := range ordered {
		views = append(views, botShowApprover{Name: ordered[index].Name, Scope: c.approverScope(ordered[index].Holder)})
	}
	return views
}

func approverOrder(left, right authz.Approver) int {
	if rank := cmp.Compare(approverRank(left), approverRank(right)); rank != 0 {
		return rank
	}
	if byName := strings.Compare(left.Name, right.Name); byName != 0 {
		return byName
	}
	return strings.Compare(left.Person, right.Person)
}

func approverRank(approver authz.Approver) int {
	if approver.Holder == authz.Human(authz.RoleOwner) {
		return 0
	}
	return 1
}

func (c commands) approverScope(holder authz.Holder) string {
	if holder == authz.Human(authz.RoleOwner) {
		return c.text(clitext.HostBotApproverOwner, nil)
	}
	return c.text(clitext.HostBotApproverOperator, nil)
}

func (c commands) fillRoles(standing *gateway.BotStanding, view *botShowView) {
	if c.BotMappings == nil {
		return
	}
	mappings, err := c.BotMappings()
	if err != nil {
		slog.Warn("bot roles not read", "err", err)
		return
	}
	names, held := mappedGroups(standing.Groups, mappings)
	if len(names) == 0 {
		return
	}
	view.Access.Roles = names
	view.Access.RolesScope = c.rolesScope(held)
}

func mappedGroups(groups []gateway.BotGroup, mappings map[string]authz.Role) ([]string, []authz.Role) {
	var names []string
	var roles []authz.Role
	for index := range groups {
		group := &groups[index]
		role, mapped := mappings[group.ID]
		if !mapped || group.Name == "" || !authz.MappableRole(role) {
			continue
		}
		names = append(names, group.Name)
		roles = append(roles, role)
	}
	slices.Sort(names)
	return slices.Compact(names), roles
}

func (c commands) rolesScope(held []authz.Role) string {
	var scopes []string
	if slices.Contains(held, authz.RoleMember) {
		scopes = append(scopes, c.text(clitext.HostBotRolesMember, nil))
	}
	if slices.Contains(held, authz.RoleViewer) {
		scopes = append(scopes, c.text(clitext.HostBotRolesViewer, nil))
	}
	return strings.Join(scopes, ", ")
}
