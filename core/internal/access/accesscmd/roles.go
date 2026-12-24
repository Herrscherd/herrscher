package accesscmd

import (
	"context"
	"maps"
	"slices"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/access"
	"github.com/Herrscherd/herrscher/core/internal/authz"
)

type assignmentView struct {
	Role  string `json:"role"`
	Label string `json:"label,omitempty"`
}

type assignmentTable map[string]assignmentView

func (c commands) list(_ context.Context, _ contracts.Input) (contracts.Result, error) {
	assignments := c.Roles.Assignments()
	table := make(assignmentTable, len(assignments))
	for principal, assignment := range assignments {
		table[principal] = assignmentView{Role: assignment.Role, Label: assignment.Label}
	}
	return contracts.DataResult(table), nil
}

func (c commands) grant(_ context.Context, input contracts.Input) (contracts.Result, error) {
	named := operandsOf(input, paramPrincipal)
	if named.holder == "" {
		return contracts.Result{}, errGrantPrincipalMissing
	}
	first, err := c.Roles.Grant(named.holder, access.Assignment{Role: named.role, Label: strings.TrimSpace(input.Get(paramLabel))})
	if err != nil {
		return contracts.Result{}, err
	}
	said := c.text(clitext.HostRoleGranted, clitext.Params{clitext.ParamPrincipal: named.holder, clitext.ParamRole: named.role})
	if first {
		said += "\n" + c.text(clitext.HostRoleFirstGrant, nil)
	}
	return contracts.DataResult(said), nil
}

func (c commands) revoke(_ context.Context, input contracts.Input) (contracts.Result, error) {
	principal := cli.FirstOperand(input.Get(paramPrincipal), input.Rest)
	if principal == "" {
		return contracts.Result{}, ErrPrincipalMissing
	}
	last, err := c.Roles.Revoke(principal)
	if err != nil {
		return contracts.Result{}, err
	}
	var key clitext.Key = clitext.HostRoleRevoked
	if last {
		key = clitext.HostRoleRevokedLast
	}
	return contracts.DataResult(c.text(key, clitext.Params{clitext.ParamPrincipal: principal})), nil
}

func (c commands) show(_ context.Context, input contracts.Input) (contracts.Result, error) {
	principal := cli.FirstOperand(input.Get(paramPrincipal), input.Rest)
	if principal == "" {
		return contracts.Result{}, ErrPrincipalMissing
	}
	holder, err := c.Roles.HolderNamed(principal)
	if err != nil {
		return contracts.Result{}, err
	}
	held := c.text(clitext.HostRoleHolds, clitext.Params{clitext.ParamPrincipal: principal, clitext.ParamRole: holder.String()})
	return contracts.DataResult(held + "\n" + ScopeText(c.Messages, c.Language(), authz.Describe(holder, c.Verbs()))), nil
}

func (t assignmentTable) RenderText(messages *clitext.Messages, lang i18n.Language) (string, error) {
	voice := messages.For(lang)
	var body strings.Builder
	if len(t) == 0 {
		_, _ = body.WriteString(voice.Text(clitext.HostRoleNone, nil) + "\n" + voice.Text(clitext.HostRoleFirstGrant, nil) + "\n")
	}
	for _, principal := range slices.Sorted(maps.Keys(t)) {
		_, _ = body.WriteString("- " + principal + "  " + t[principal].text() + "\n")
	}
	_, _ = body.WriteString("\n" + voice.Text(clitext.HostRoleGrantable, clitext.Params{clitext.ParamRoles: clitext.Choices(access.Names(authz.GrantableRoles()))}) + "\n")
	_, _ = body.WriteString(voice.Text(clitext.HostRoleAgentNote, nil))
	return body.String(), nil
}

func (v assignmentView) text() string {
	if v.Label == "" {
		return v.Role
	}
	return v.Role + "  (" + v.Label + ")"
}

// ScopeText tells in lang what a role runs.
func ScopeText(messages *clitext.Messages, lang i18n.Language, scope authz.Scope) string {
	voice := messages.For(lang)
	if !scope.Defined {
		return voice.Text(clitext.HostRoleUndefined, nil)
	}
	runs := voice.Text(clitext.HostRoleRunsAll, nil)
	if !scope.ByExceptions {
		runs = voice.Text(clitext.HostRoleRuns, clitext.Params{clitext.ParamVerbs: clitext.Enumeration(scope.Allow)})
	}
	if len(scope.Deny) == 0 {
		return runs
	}
	return runs + "\n" + voice.Text(clitext.HostRoleNever, clitext.Params{clitext.ParamVerbs: clitext.Enumeration(scope.Deny)})
}
