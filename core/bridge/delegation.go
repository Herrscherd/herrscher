package bridge

import (
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/internal/trailer"
)

const delegationIntro = "You can hand a full mission to another agent. It runs autonomously in its own " +
	"isolated worktree on its own backend and reports back to you when it is done " +
	"(async: you keep talking to the human meanwhile). To trigger it, end your reply " +
	"with ONE trailer line:\n" +
	"  ⟢ delegate: <agent> " + trailer.Separator + " <mission>   spawn a named worker and get its result back\n" +
	"  ⟢ route: <mission>                let the host pick the best-matching agent\n" +
	"When a worker's result later lands in your turn, synthesize it for the human. " +
	"This requires your session to be an isolated, committed worktree."

const delegationRoleIntro = "Some agents below list worker roles. A role runs its worker on a model set " +
	"for that role, which may be a smaller and cheaper one. Name a role after the agent with a slash: " +
	"\"⟢ delegate: <agent>/<role> " + trailer.Separator + " <mission>\" for one worker, " +
	"\"⟢ fanout: <agent>/<role> " + trailer.Separator + " <task> ;; <task>\" for a cohort on that role, " +
	"and \"⟢ route/<role>: <mission>\" to let the host pick, among the agents declaring that role, the best match. " +
	"Use only the roles listed for an agent."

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
	var out strings.Builder
	out.WriteString("<delegation>\n")
	out.WriteString(delegationIntro)
	if hasWorkerRoles(roles) {
		out.WriteString("\n")
		out.WriteString(delegationRoleIntro)
	}
	out.WriteString("\nAvailable agents:\n")
	for _, info := range agents {
		out.WriteString(delegationLine(info, roles[info.Name]))
		if cause, broken := unreadable[info.Name]; broken {
			out.WriteString(unreadableRolesLine(log, info.Name, cause, lang))
		}
	}
	out.WriteString("</delegation>")
	return out.String()
}

func unreadableRolesLine(log *slog.Logger, agent, cause string, lang i18n.Language) string {
	text := newBridgeMessages(log).render(lang, "delegation.roles_unreadable", map[string]any{"Name": agent, detailParam: cause})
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

func delegationLine(agent contracts.AgentInfo, roles map[string]string) string {
	backend := agent.Backend
	if backend == "" {
		backend = "host default"
	}
	line := fmt.Sprintf("  - %s (backend: %s)", agent.Name, backend)
	if agent.Summary != "" {
		line += ": " + agent.Summary
	}
	if len(agent.Tags) > 0 {
		line += " [" + strings.Join(agent.Tags, " ") + "]"
	}
	if len(roles) > 0 {
		line += " roles: " + workerRoleList(roles)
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
