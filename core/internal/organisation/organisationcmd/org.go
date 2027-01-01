package organisationcmd

import (
	"context"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/organisation"
	"github.com/Herrscherd/herrscher/core/localized"
)

var (
	errOrgOperand       = localized.NewSentinel(clitext.HostFaultOrgOperand, "herrscher: an organisation operand is missing or malformed")
	errOrgMemberOperand = localized.NewSentinel(clitext.HostFaultOrgMemberOperand, "herrscher: name the member to remove, by identifier, after the organisation")
)

func (c commands) create(ctx context.Context, input command.Input) (contracts.Result, error) {
	name, err := c.orgOperand(input)
	if err != nil {
		return contracts.Result{}, err
	}
	if err := c.Organisations.Create(ctx, name); err != nil {
		return contracts.Result{}, err
	}
	return c.said(clitext.HostOrgCreated, clitext.Params{clitext.ParamName: name}), nil
}

func (c commands) invite(ctx context.Context, input command.Input) (contracts.Result, error) {
	name, err := c.orgOperand(input)
	if err != nil {
		return contracts.Result{}, err
	}
	role, err := c.roleOf(input)
	if err != nil {
		return contracts.Result{}, err
	}
	invitation, err := c.Organisations.Invite(ctx, name, role)
	if err != nil {
		return contracts.Result{}, err
	}
	invited := c.text(clitext.HostOrgInvited, clitext.Params{
		clitext.ParamName:    name,
		clitext.ParamRole:    string(role),
		clitext.ParamExpires: invitation.Expires.Format(clitext.MinuteLayout),
		clitext.ParamToken:   invitation.Token,
	})
	return contracts.DataResult(invited + "\n" + c.text(clitext.ProjectInviteWarning, nil)), nil
}

func (c commands) join(ctx context.Context, input command.Input) (contracts.Result, error) {
	token := operand(input, 0)
	if token == "" {
		return contracts.Result{}, c.Messages.CausedFailure(i18n.English, errOrgOperand, clitext.OrgTokenMissing, nil)
	}
	org, role, err := c.Organisations.Join(ctx, token)
	if err != nil {
		return contracts.Result{}, err
	}
	return c.said(clitext.HostOrgJoined, clitext.Params{clitext.ParamName: org.Name, clitext.ParamRole: string(role)}), nil
}

func (c commands) members(ctx context.Context, input command.Input) (contracts.Result, error) {
	name, err := c.orgOperand(input)
	if err != nil {
		return contracts.Result{}, err
	}
	members, err := c.Organisations.Members(ctx, name)
	if err != nil {
		return contracts.Result{}, err
	}
	return cli.Rendered(members, func(*clitext.Messages, i18n.Language) (string, error) {
		rows := make([]string, 0, len(members))
		for _, member := range members {
			rows = append(rows, c.text(clitext.HostOrgMemberRow, clitext.Params{clitext.ParamPerson: member.Person, clitext.ParamRole: string(member.Role)}))
		}
		return strings.Join(rows, "\n"), nil
	}), nil
}

func (c commands) leave(ctx context.Context, input command.Input) (contracts.Result, error) {
	name, err := c.orgOperand(input)
	if err != nil {
		return contracts.Result{}, err
	}
	if err := c.Organisations.Leave(ctx, name); err != nil {
		return contracts.Result{}, err
	}
	return c.said(clitext.HostOrgLeft, clitext.Params{clitext.ParamName: name}), nil
}

func (c commands) remove(ctx context.Context, input command.Input) (contracts.Result, error) {
	name, err := c.orgOperand(input)
	if err != nil {
		return contracts.Result{}, err
	}
	member := operand(input, 1)
	if member == "" {
		return contracts.Result{}, c.Messages.CausedFailure(i18n.English, errOrgMemberOperand, clitext.OrgMemberMissing, nil)
	}
	if err := c.Organisations.Remove(ctx, name, member); err != nil {
		return contracts.Result{}, err
	}
	return c.said(clitext.HostOrgMemberRemoved, clitext.Params{clitext.ParamName: name, clitext.ParamPerson: member}), nil
}

func (c commands) orgOperand(input command.Input) (string, error) {
	name := operand(input, 0)
	if name == "" {
		return "", c.Messages.CausedFailure(i18n.English, errOrgOperand, clitext.OrgNameMissing, nil)
	}
	if !organisation.ValidName(name) {
		return "", c.Messages.CausedFailure(i18n.English, errOrgOperand, clitext.OrgNameInvalid, nil)
	}
	return name, nil
}

func (c commands) roleOf(input command.Input) (organisation.Role, error) {
	word := strings.TrimSpace(input.Get(paramRole))
	if word == "" {
		return organisation.RoleMember, nil
	}
	role, err := organisation.ParseRole(word)
	if err != nil {
		return "", c.Messages.Failure(i18n.English, err, clitext.HostFaultOrgRoleInvalid, clitext.Params{clitext.ParamChoices: clitext.Choices(organisation.RoleNames())})
	}
	return role, nil
}
