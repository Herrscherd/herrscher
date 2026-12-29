package projectscmd

import (
	"context"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher/core/clitext"
)

func (c commands) addMember(ctx context.Context, input command.Input) (contracts.Result, error) {
	member, err := c.filled(input, paramMember, clitext.ProjectHintMember)
	if err != nil {
		return contracts.Result{}, err
	}
	role, err := c.role(input)
	if err != nil {
		return contracts.Result{}, err
	}
	project, err := c.Projects.AddMember(ctx, input.Get(paramProject), member, role)
	if err != nil {
		return contracts.Result{}, err
	}
	return c.answered(project, clitext.ProjectMemberAdded, clitext.Params{clitext.ParamName: project.Name, clitext.ParamMember: member, clitext.ParamRole: c.roleLabel(role)}), nil
}

func (c commands) removeMember(ctx context.Context, input command.Input) (contracts.Result, error) {
	member, err := c.filled(input, paramMember, clitext.ProjectHintMember)
	if err != nil {
		return contracts.Result{}, err
	}
	project, err := c.Projects.RemoveMember(ctx, input.Get(paramProject), member)
	if err != nil {
		return contracts.Result{}, err
	}
	return c.answered(project, clitext.ProjectMemberRemoved, clitext.Params{clitext.ParamName: project.Name, clitext.ParamMember: member}), nil
}

func (c commands) setMemberRole(ctx context.Context, input command.Input) (contracts.Result, error) {
	member, err := c.filled(input, paramMember, clitext.ProjectHintMember)
	if err != nil {
		return contracts.Result{}, err
	}
	role, err := c.role(input)
	if err != nil {
		return contracts.Result{}, err
	}
	project, err := c.Projects.SetMemberRole(ctx, input.Get(paramProject), member, role)
	if err != nil {
		return contracts.Result{}, err
	}
	return c.answered(project, clitext.ProjectMemberRoleSet, clitext.Params{clitext.ParamName: project.Name, clitext.ParamMember: member, clitext.ParamRole: c.roleLabel(role)}), nil
}

func (c commands) invite(ctx context.Context, input command.Input) (contracts.Result, error) {
	role, err := c.role(input)
	if err != nil {
		return contracts.Result{}, err
	}
	project, invitation, err := c.Projects.Invite(ctx, input.Get(paramProject), role)
	if err != nil {
		return contracts.Result{}, err
	}
	view := invitationOf(project, role, invitation)
	invited := c.text(clitext.ProjectInvited, clitext.Params{
		clitext.ParamName:    view.Name,
		clitext.ParamRole:    c.roleLabel(role),
		clitext.ParamExpires: view.Expires,
		clitext.ParamToken:   view.Token,
	})
	return shown(view, invited+"\n"+c.text(clitext.ProjectInviteWarning, nil)), nil
}

func (c commands) revokeInvite(ctx context.Context, input command.Input) (contracts.Result, error) {
	token, err := c.token(input)
	if err != nil {
		return contracts.Result{}, err
	}
	project, err := c.Projects.RevokeInvite(ctx, token)
	if err != nil {
		return contracts.Result{}, err
	}
	return c.said(clitext.ProjectInviteRevoked, clitext.Params{clitext.ParamName: project}), nil
}

func (c commands) join(ctx context.Context, input command.Input) (contracts.Result, error) {
	token, err := c.token(input)
	if err != nil {
		return contracts.Result{}, err
	}
	project, role, err := c.Projects.Join(ctx, token)
	if err != nil {
		return contracts.Result{}, err
	}
	return c.said(clitext.ProjectJoined, clitext.Params{clitext.ParamName: project, clitext.ParamRole: c.roleLabel(role)}), nil
}
