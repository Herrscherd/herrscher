package host

import (
	"context"
	"encoding/json"
	"sort"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/declare"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

type roleMapRefusedError struct {
	Message string
}

func (e *roleMapRefusedError) Error() string {
	return e.Message
}

func roleMapAddVerb(cliMessages *clitext.Messages, lang languageSource, store *state.State) contracts.Cmd {
	return declare.Cmd(contracts.New("role", "map", "add").Access("role", contracts.LevelAdmin).
		Help(clitext.CmdHelpRoleMapAdd).
		ValueParam("group", clitext.CmdParamRoleMapGroup, false).
		ValueParam("role", clitext.CmdParamRoleMapRole, false).
		Do(func(_ context.Context, in contracts.Input) (contracts.Result, error) {
			return cli.Data(addRoleMapping(cliMessages, lang(), store, in))
		}))
}

func addRoleMapping(cliMessages *clitext.Messages, lang i18n.Language, store *state.State, in contracts.Input) (string, error) {
	group, role := parseMapOperands(in)
	text := replyText(cliMessages, lang)
	if group == "" {
		return "", &roleMapRefusedError{Message: text.Text(clitext.HostRoleMapGroupMissing, nil)}
	}
	if role == string(authz.RoleOwner) {
		return "", &roleMapRefusedError{Message: text.Text(clitext.HostRoleMapOwnerRefused, nil)}
	}
	if !authz.MappableRole(role) {
		return "", &roleMapRefusedError{Message: text.Text(clitext.HostRoleMapUnknownRole, clitext.Params{clitext.ParamRole: role, clitext.ParamRoles: clitext.Choices(mappableRoles())})}
	}
	if err := store.SetRoleMapping(group, role); err != nil {
		return "", err
	}
	return text.Text(clitext.HostRoleMapAdded, clitext.Params{clitext.ParamGroup: group, clitext.ParamRole: role}), nil
}

func roleMapRemoveVerb(cliMessages *clitext.Messages, lang languageSource, store *state.State) contracts.Cmd {
	return declare.Cmd(contracts.New("role", "map", "remove").Access("role", contracts.LevelAdmin).
		Help(clitext.CmdHelpRoleMapRemove).
		ValueParam("group", clitext.CmdParamRoleMapGroup, false).
		Do(func(_ context.Context, in contracts.Input) (contracts.Result, error) {
			return cli.Data(removeRoleMapping(cliMessages, lang(), store, in))
		}))
}

func removeRoleMapping(cliMessages *clitext.Messages, lang i18n.Language, store *state.State, in contracts.Input) (string, error) {
	group, _ := parseMapOperands(in)
	text := replyText(cliMessages, lang)
	if group == "" {
		return "", &roleMapRefusedError{Message: text.Text(clitext.HostRoleMapGroupMissing, nil)}
	}
	removed, err := store.RemoveRoleMapping(group)
	if err != nil {
		return "", err
	}
	if !removed {
		return "", &roleMapRefusedError{Message: text.Text(clitext.HostRoleMapAbsent, clitext.Params{clitext.ParamGroup: group})}
	}
	return text.Text(clitext.HostRoleMapRemoved, clitext.Params{clitext.ParamGroup: group}), nil
}

func roleMapListVerb(cliMessages *clitext.Messages, lang languageSource, store *state.State) contracts.Cmd {
	return declare.Cmd(contracts.New("role", "map", "list").Reads().
		Help(clitext.CmdHelpRoleMapList).
		Do(func(_ context.Context, in contracts.Input) (contracts.Result, error) {
			return cli.Data(listRoleMappings(cliMessages, lang(), store, in.JSON))
		}))
}

func listRoleMappings(cliMessages *clitext.Messages, lang i18n.Language, store *state.State, asJSON bool) (string, error) {
	table := store.RoleMappingTable()
	if asJSON {
		body, err := json.Marshal(table)
		return string(body), err
	}
	if len(table) == 0 {
		return replyText(cliMessages, lang).Text(clitext.HostRoleMapNone, nil), nil
	}
	var body strings.Builder
	for _, group := range sortedGroups(table) {
		_, _ = body.WriteString("- " + group + "  " + table[group] + "\n")
	}
	return body.String(), nil
}

func parseMapOperands(input contracts.Input) (string, string) {
	rest := input.Rest
	group := strings.TrimSpace(input.Get("group"))
	if group == "" && len(rest) > 0 {
		group, rest = strings.TrimSpace(rest[0]), rest[1:]
	}
	role := strings.TrimSpace(input.Get("role"))
	if role == "" && len(rest) > 0 {
		role = strings.TrimSpace(rest[len(rest)-1])
	}
	return group, role
}

func mappableRoles() []string {
	var out []string
	for _, role := range authz.GrantableRoles() {
		if authz.MappableRole(role) {
			out = append(out, role)
		}
	}
	return out
}

func sortedGroups(table map[string]string) []string {
	out := make([]string, 0, len(table))
	for group := range table {
		out = append(out, group)
	}
	sort.Strings(out)
	return out
}
