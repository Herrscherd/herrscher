package manager

import (
	"context"
	"strings"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/organisation"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const projectInviteTTL = 24 * time.Hour

func (h *Handler) projectInviteRun(ctx context.Context, input contracts.Input) (contracts.Result, error) {
	project, err := h.projectManaged(ctx, input)
	if err != nil {
		return contracts.Result{}, err
	}
	role, err := h.projectRoleInput(input)
	if err != nil {
		return contracts.Result{}, err
	}
	token, err := organisation.NewInviteToken()
	if err != nil {
		return contracts.Result{}, h.causedBy(clitext.HostErrPersist, clitext.Params{}, err)
	}
	now := time.Now()
	expires := now.Add(projectInviteTTL)
	issuer, err := h.actorOfCaller(ctx)
	if err != nil {
		return contracts.Result{}, h.projectFault(project.Name, err)
	}
	err = h.persisted(func() error {
		return h.st.IssueProjectInvite(project.Name, role, issuer, organisation.InviteDigest(token), expires, now)
	})
	if err != nil {
		return contracts.Result{}, h.projectFault(project.Name, err)
	}
	reply := h.text(clitext.ProjectInvited, clitext.Params{
		clitext.ParamName:    project.Name,
		clitext.ParamRole:    h.roleLabel(role),
		clitext.ParamExpires: expires.Format(time.RFC3339),
		clitext.ParamToken:   token,
	})
	return h.projectInviteReply(project, role, expires, token, reply+"\n"+h.text(clitext.ProjectInviteWarning, nil))
}

type projectInviteView struct {
	Name    string   `json:"name"`
	Repos   []string `json:"repos"`
	Role    string   `json:"role"`
	Expires string   `json:"expires"`
	Token   string   `json:"token"`
}

func (h *Handler) projectInviteReply(project state.Project, role state.ProjectRole, expires time.Time, token, text string) (contracts.Result, error) {
	repos := project.Repos
	if repos == nil {
		repos = []string{}
	}
	return cli.Rendered(projectInviteView{Name: project.Name, Repos: repos, Role: string(role), Expires: expires.Format(time.RFC3339), Token: token}, staticText(text)), nil
}

func (h *Handler) projectInviteRevokeRun(ctx context.Context, input contracts.Input) (contracts.Result, error) {
	token := strings.TrimSpace(firstOperand(input))
	if token == "" {
		return contracts.Result{}, &InvalidValueError{Field: "token", Value: "", Hint: h.text(clitext.ProjectHintToken, nil)}
	}
	revoker, err := h.actorOfCaller(ctx)
	if err != nil {
		return contracts.Result{}, h.projectFault("", err)
	}
	var name string
	err = h.persisted(func() error {
		var revokeErr error
		name, revokeErr = h.st.RevokeProjectInvite(organisation.InviteDigest(token), revoker)
		return revokeErr
	})
	if err != nil {
		return contracts.Result{}, h.projectFault("", err)
	}
	return contracts.DataResult(h.text(clitext.ProjectInviteRevoked, clitext.Params{clitext.ParamName: name})), nil
}

func (h *Handler) projectJoinRun(ctx context.Context, input contracts.Input) (contracts.Result, error) {
	token := strings.TrimSpace(firstOperand(input))
	if token == "" {
		return contracts.Result{}, &InvalidValueError{Field: "token", Value: "", Hint: h.text(clitext.ProjectHintToken, nil)}
	}
	var name string
	var role state.ProjectRole
	joiner, err := h.actorOfCaller(ctx)
	if err != nil {
		return contracts.Result{}, h.projectFault("", err)
	}
	err = h.persisted(func() error {
		var joinErr error
		name, role, joinErr = h.st.AcceptProjectInvite(organisation.InviteDigest(token), joiner, time.Now())
		return joinErr
	})
	if err != nil {
		return contracts.Result{}, h.projectFault("", err)
	}
	return contracts.DataResult(h.text(clitext.ProjectJoined, clitext.Params{clitext.ParamName: name, clitext.ParamRole: h.roleLabel(role)})), nil
}

func firstOperand(input contracts.Input) string {
	if len(input.Rest) == 0 {
		return ""
	}
	return input.Rest[0]
}
