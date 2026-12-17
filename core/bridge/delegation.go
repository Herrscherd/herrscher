package bridge

import (
	"log/slog"
	"maps"
	"slices"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
)

const (
	delegationIntroKey       = "delegation.intro"
	delegationRoleIntroKey   = "delegation.role_intro"
	delegationAgentsLabelKey = "delegation.agents_label"
	delegationAgentKey       = "delegation.agent"
	delegationHostDefaultKey = "delegation.host_default"
	delegationRolesKey       = "delegation.roles"
	backendParam             = "Backend"
	rolesParam               = "Roles"
)

type rosterSnapshot interface {
	AgentsAndUnreadableWorkerRoles(lang i18n.Language) ([]contracts.AgentInfo, map[string]string)
}

func delegationBlock(log *slog.Logger, roster contracts.RosterProvider, lang i18n.Language) string {
	if roster == nil {
		return ""
	}
	rows, unreadable := readRoster(roster, lang)
	agents, roles := groupRoster(rows)
	if len(agents) == 0 {
		return ""
	}
	messages := newBridgeMessages(log)
	var out strings.Builder
	out.WriteString("<delegation>\n")
	out.WriteString(messages.render(lang, delegationIntroKey, nil))
	if hasWorkerRoles(roles) {
		out.WriteString("\n")
		out.WriteString(messages.render(lang, delegationRoleIntroKey, nil))
	}
	out.WriteString("\n")
	out.WriteString(messages.render(lang, delegationAgentsLabelKey, nil))
	out.WriteString("\n")
	for _, info := range agents {
		out.WriteString(delegationLine(messages, lang, info, roles[info.Name]))
		if cause, broken := unreadable[info.Name]; broken {
			out.WriteString(unreadableRolesLine(messages, info.Name, cause, lang))
		}
	}
	out.WriteString("</delegation>")
	return out.String()
}

func unreadableRolesLine(messages *bridgeMessages, agent, cause string, lang i18n.Language) string {
	text := messages.renderCaused(lang, "delegation.roles_unreadable", map[string]any{nameParam: agent}, cause)
	return "    " + text + "\n"
}

func hasWorkerRoles(roles map[string]map[string]string) bool {
	for _, agentRoles := range roles {
		if len(agentRoles) > 0 {
			return true
		}
	}
	return false
}

func groupRoster(rows []contracts.AgentInfo) ([]contracts.AgentInfo, map[string]map[string]string) {
	var agents []contracts.AgentInfo
	roles := make(map[string]map[string]string)
	for _, row := range rows {
		if row.Role == "" {
			agents = append(agents, row)
			continue
		}
		if roles[row.Name] == nil {
			roles[row.Name] = make(map[string]string)
		}
		roles[row.Name][row.Role] = row.Model
	}
	return agents, roles
}

func readRoster(roster contracts.RosterProvider, lang i18n.Language) ([]contracts.AgentInfo, map[string]string) {
	if snapshot, ok := roster.(rosterSnapshot); ok {
		return snapshot.AgentsAndUnreadableWorkerRoles(lang)
	}
	return roster.Agents(), nil
}

func delegationLine(messages *bridgeMessages, lang i18n.Language, agent contracts.AgentInfo, roles map[string]string) string {
	backend := agent.Backend
	if backend == "" {
		backend = messages.render(lang, delegationHostDefaultKey, nil)
	}
	line := "  - " + messages.render(lang, delegationAgentKey, map[string]any{nameParam: agent.Name, backendParam: backend})
	if agent.Summary != "" {
		line += ": " + agent.Summary
	}
	if len(agent.Tags) > 0 {
		line += " [" + strings.Join(agent.Tags, " ") + "]"
	}
	if len(roles) > 0 {
		line += " " + messages.render(lang, delegationRolesKey, map[string]any{rolesParam: workerRoleList(roles)})
	}
	return line + "\n"
}

func workerRoleList(roles map[string]string) string {
	names := slices.Sorted(maps.Keys(roles))
	pairs := make([]string, 0, len(names))
	for _, name := range names {
		pairs = append(pairs, name+"="+roles[name])
	}
	return strings.Join(pairs, ", ")
}
