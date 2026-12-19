package host

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func displayNames[T fmt.Stringer](values []T) []string {
	names := make([]string, len(values))
	for i, value := range values {
		names[i] = value.String()
	}
	return names
}

func addRoleCommands(reg *cli.Registry, cliMessages *clitext.Messages, lang languageSource, hostState *state.State, classOf connectorClassOf) error {
	reg.SetHelpParams(clitext.CmdParamRoleGrantRole, clitext.Params{"Roles": clitext.Choices(displayNames(authz.GrantableRoles()))})
	reg.SetHelpParams(clitext.CmdParamRoleMapRole, clitext.Params{"Roles": clitext.Choices(displayNames(authz.MappableRoles()))})
	{
		var verbs cli.Declared
		verbs.Add(roleListVerb(cliMessages, lang, hostState))
		verbs.Add(roleGrantVerb(cliMessages, lang, hostState))
		verbs.Add(roleRevokeVerb(cliMessages, lang, hostState))
		verbs.Add(roleShowVerb(cliMessages, lang, hostState, reg, classOf))
		verbs.Add(roleMapAddVerb(cliMessages, lang, hostState))
		verbs.Add(roleMapRemoveVerb(cliMessages, lang, hostState))
		verbs.Add(roleMapListVerb(cliMessages, lang, hostState))
		return verbs.AddTo(reg)
	}
}

func roleListVerb(cliMessages *clitext.Messages, lang languageSource, store *state.State) (contracts.Cmd, error) {
	return contracts.New("role", "list").Reads().
		Help(clitext.CmdHelpRoleList).
		Do(func(_ context.Context, in contracts.Input) (contracts.Result, error) {
			return cli.Data(listRoles(cliMessages, lang(), store, in.JSON))
		})
}

func listRoles(cliMessages *clitext.Messages, lang i18n.Language, st *state.State, asJSON bool) (string, error) {
	assignments := st.RoleAssignments()
	if asJSON {
		body, err := json.Marshal(assignments)
		return string(body), err
	}
	var body strings.Builder
	writeRoleAssignments(cliMessages, lang, &body, assignments)
	_, _ = body.WriteString(replyText(cliMessages, lang).Text(clitext.HostRoleGrantable, clitext.Params{clitext.ParamRoles: clitext.Choices(displayNames(authz.GrantableRoles()))}) + "\n")
	_, _ = body.WriteString(replyText(cliMessages, lang).Text(clitext.HostRoleAgentNote, nil))
	return body.String(), nil
}

func writeRoleAssignments(cliMessages *clitext.Messages, lang i18n.Language, body *strings.Builder, assignments map[string]state.RoleAssignment) {
	if len(assignments) == 0 {
		_, _ = body.WriteString(replyText(cliMessages, lang).Text(clitext.HostRoleNone, nil) + "\n")
		_, _ = body.WriteString(replyText(cliMessages, lang).Text(clitext.HostRoleFirstGrant, nil) + "\n\n")
		return
	}
	for _, principal := range sortedPrincipals(assignments) {
		agent := assignments[principal]
		line := "- " + principal + "  " + agent.Role
		if agent.Label != "" {
			line += "  (" + agent.Label + ")"
		}
		_, _ = body.WriteString(line + "\n")
	}
	_, _ = body.WriteString("\n")
}

func roleGrantVerb(cliMessages *clitext.Messages, lang languageSource, store *state.State) (contracts.Cmd, error) {
	return contracts.New("role", "grant").Access("role", contracts.LevelAdmin).
		Help(clitext.CmdHelpRoleGrant).
		ValueParam("principal", clitext.CmdParamRoleGrantPrincipal, false).
		ValueParam("role", clitext.CmdParamRoleGrantRole, false).
		ValueParam("label", clitext.CmdParamRoleGrantLabel, false).
		Do(func(_ context.Context, in contracts.Input) (contracts.Result, error) {
			return cli.Data(grantRole(cliMessages, lang(), store, in))
		})
}

func grantRole(cliMessages *clitext.Messages, lang i18n.Language, store *state.State, input contracts.Input) (string, error) {
	ops := parseGrantOperands(input)
	principal, role := ops.principal, ops.role
	if err := grantable(principal, role); err != nil {
		return "", localizedGrantRefusal(cliMessages, lang, err)
	}
	assignments, err := assignmentsOf(store)
	if err != nil {
		return "", err
	}
	firstHuman := !isSessionPrincipal(principal) && !authz.HoldsHumanAssignment(assignments)
	if _, err := store.SetRole(principal, role, strings.TrimSpace(input.Get("label"))); err != nil {
		return "", err
	}
	out := replyText(cliMessages, lang).Text(clitext.HostRoleGranted, clitext.Params{clitext.ParamPrincipal: principal, clitext.ParamRole: role})
	if firstHuman {
		out += "\n" + replyText(cliMessages, lang).Text(clitext.HostRoleFirstGrant, nil)
	}
	return out, nil
}

type grantOperands struct {
	principal string
	role      string
}

func parseGrantOperands(input contracts.Input) grantOperands {
	rest := input.Rest
	principal := strings.TrimSpace(input.Get("principal"))
	if principal == "" && len(rest) > 0 {
		principal, rest = strings.TrimSpace(rest[0]), rest[1:]
	}
	role := strings.TrimSpace(input.Get("role"))
	if role == "" && len(rest) > 0 {
		role = strings.TrimSpace(rest[len(rest)-1])
	}
	return grantOperands{principal: principal, role: role}
}

func roleRevokeVerb(cliMessages *clitext.Messages, lang languageSource, store *state.State) (contracts.Cmd, error) {
	return contracts.New("role", "revoke").Access("role", contracts.LevelAdmin).
		Help(clitext.CmdHelpRoleRevoke).
		ValueParam("principal", clitext.CmdParamRoleShowPrincipal, false).
		Do(func(_ context.Context, in contracts.Input) (contracts.Result, error) {
			return cli.Data(revokeRole(cliMessages, lang(), store, in))
		})
}

func revokeRole(cliMessages *clitext.Messages, lang i18n.Language, store *state.State, in contracts.Input) (string, error) {
	principal := strings.TrimSpace(firstOf(in.Get("principal"), in.Rest))
	if principal == "" {
		return "", errPrincipalMissing
	}
	removed, err := store.RemoveRole(principal)
	if err != nil {
		return "", err
	}
	if !removed {
		return "", &noRoleError{Principal: principal}
	}
	assignments, err := assignmentsOf(store)
	if err != nil {
		return "", err
	}
	if !isSessionPrincipal(principal) && !authz.HoldsHumanAssignment(assignments) {
		return replyText(cliMessages, lang).Text(clitext.HostRoleRevokedLast, clitext.Params{clitext.ParamPrincipal: principal}), nil
	}
	return replyText(cliMessages, lang).Text(clitext.HostRoleRevoked, clitext.Params{clitext.ParamPrincipal: principal}), nil
}

func roleShowVerb(cliMessages *clitext.Messages, lang languageSource, store *state.State, reg *cli.Registry, classOf connectorClassOf) (contracts.Cmd, error) {
	return contracts.New("role", "show").Reads().
		Help(clitext.CmdHelpRoleShow).
		ValueParam("principal", clitext.CmdParamRoleShowPrincipal, false).
		Do(func(_ context.Context, in contracts.Input) (contracts.Result, error) {
			return cli.Data(showRole(cliMessages, lang(), store, reg.Index(), classOf, in))
		})
}

func showRole(cliMessages *clitext.Messages, lang i18n.Language, store *state.State, index cli.CommandIndex, classOf connectorClassOf, in contracts.Input) (string, error) {
	principal := strings.TrimSpace(firstOf(in.Get("principal"), in.Rest))
	if principal == "" {
		return "", errPrincipalMissing
	}
	holder, err := heldBy(principalNamed(principal), store)
	if err != nil {
		return "", err
	}
	return replyText(cliMessages, lang).Text(clitext.HostRoleHolds, clitext.Params{clitext.ParamPrincipal: principal, clitext.ParamRole: holder.String()}) + "\n" + describeScope(cliMessages, lang, authz.Describe(holder, classedVerbs(index, classOf))), nil
}

func describeScope(cliMessages *clitext.Messages, lang i18n.Language, scope authz.Scope) string {
	translator := replyText(cliMessages, lang)
	if !scope.Defined {
		return translator.Text(clitext.HostRoleUndefined, nil)
	}
	var out strings.Builder
	if scope.AllowAll {
		out.WriteString(translator.Text(clitext.HostRoleRunsAll, nil))
	} else {
		out.WriteString(translator.Text(clitext.HostRoleRuns, clitext.Params{clitext.ParamVerbs: clitext.Enumeration(scope.Allow)}))
	}
	if scope.Plugins {
		out.WriteString(translator.Text(clitext.HostRolePlugins, nil))
	}
	if scope.ConnectorReads {
		out.WriteString(translator.Text(clitext.HostRoleConnectorReads, nil))
	}
	if len(scope.Deny) > 0 {
		out.WriteString("\n" + translator.Text(clitext.HostRoleNever, clitext.Params{clitext.ParamVerbs: clitext.Enumeration(scope.Deny)}))
	}
	return out.String()
}

func isSessionPrincipal(principal string) bool {
	return strings.HasPrefix(principal, authz.SessionPrefix)
}

func principalNamed(principal string) authz.Principal {
	if session, ok := strings.CutPrefix(principal, authz.SessionPrefix); ok {
		return authz.SessionPrincipal(session)
	}
	return authz.Principal{ID: principal}
}

func localizedGrantRefusal(cliMessages *clitext.Messages, lang i18n.Language, err error) error {
	refusal, refused := any(err).(roleRefusal)
	if !refused {
		return err
	}
	return cliMessages.Failure(lang, err, refusal.refusalKey(), refusal.refusalParams(lang))
}

func grantable(principal, role string) error {
	if principal == "" {
		return errPrincipalExample
	}
	if principal == authz.LocalPrincipal {
		return errLocalPrincipalRole
	}
	if isSessionPrincipal(principal) {
		if role == "" {
			return &roleRequiredError{Grantable: displayNames(authz.SessionGrantableHolders())}
		}
		holder, err := authz.ParseSessionHolder(role)
		if err != nil || !authz.GrantableToSession(holder) {
			return &sessionRoleError{Principal: principal}
		}
		return nil
	}
	if role == "" {
		return &roleRequiredError{Grantable: displayNames(authz.GrantableRoles())}
	}
	parsed, err := authz.ParseRole(role)
	if err != nil || !authz.Grantable(parsed) {
		return &unknownRoleError{Role: role, Grantable: displayNames(authz.GrantableRoles())}
	}
	return nil
}

func sortedPrincipals(assignments map[string]state.RoleAssignment) []string {
	out := make([]string, 0, len(assignments))
	for k := range assignments {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func classedVerbs(index cli.CommandIndex, classOf connectorClassOf) []authz.Verb {
	verbs := index.Verbs()
	for i := range verbs {
		verbs[i].Connector = classOf(verbs[i].Path)
	}
	return verbs
}
