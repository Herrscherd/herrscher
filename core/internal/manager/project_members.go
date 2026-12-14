package manager

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const (
	memberInput     = "member"
	roleInput       = "role"
	hostInput       = "host"
	visibilityInput = "visibility"
)

type projectChange func(by state.Actor, now time.Time) error

func (h *Handler) projectAddRun(ctx context.Context, input contracts.Input) (contracts.Result, error) {
	project, err := h.projectManaged(ctx, input)
	if err != nil {
		return contracts.Result{}, err
	}
	member, err := h.requiredInput(input, memberInput, clitext.ProjectHintMember)
	if err != nil {
		return contracts.Result{}, err
	}
	role, err := h.projectRoleInput(input)
	if err != nil {
		return contracts.Result{}, err
	}
	text := h.text(clitext.ProjectMemberAdded, clitext.Params{clitext.ParamName: project.Name, clitext.ParamMember: member, clitext.ParamRole: h.roleLabel(role)})
	return h.commitProjectChange(ctx, input, project, func(by state.Actor, now time.Time) error {
		return h.st.AddProjectMember(project.Name, member, role, by, now)
	}, text)
}

func (h *Handler) projectRemoveRun(ctx context.Context, input contracts.Input) (contracts.Result, error) {
	project, err := h.projectManaged(ctx, input)
	if err != nil {
		return contracts.Result{}, err
	}
	member, err := h.requiredInput(input, memberInput, clitext.ProjectHintMember)
	if err != nil {
		return contracts.Result{}, err
	}
	text := h.text(clitext.ProjectMemberRemoved, clitext.Params{clitext.ParamName: project.Name, clitext.ParamMember: member})
	return h.commitProjectChange(ctx, input, project, func(by state.Actor, now time.Time) error {
		return h.st.RemoveProjectMember(project.Name, member, by, now)
	}, text)
}

func (h *Handler) projectRoleRun(ctx context.Context, input contracts.Input) (contracts.Result, error) {
	project, err := h.projectManaged(ctx, input)
	if err != nil {
		return contracts.Result{}, err
	}
	member, err := h.requiredInput(input, memberInput, clitext.ProjectHintMember)
	if err != nil {
		return contracts.Result{}, err
	}
	role, err := h.projectRoleInput(input)
	if err != nil {
		return contracts.Result{}, err
	}
	text := h.text(clitext.ProjectMemberRoleSet, clitext.Params{clitext.ParamName: project.Name, clitext.ParamMember: member, clitext.ParamRole: h.roleLabel(role)})
	return h.commitProjectChange(ctx, input, project, func(by state.Actor, now time.Time) error {
		return h.st.SetProjectMemberRole(project.Name, member, role, by, now)
	}, text)
}

func (h *Handler) projectHostAddRun(ctx context.Context, input contracts.Input) (contracts.Result, error) {
	project, err := h.projectManaged(ctx, input)
	if err != nil {
		return contracts.Result{}, err
	}
	host, err := h.requiredInput(input, hostInput, clitext.ProjectHintHost)
	if err != nil {
		return contracts.Result{}, err
	}
	text := h.text(clitext.ProjectHostAdded, clitext.Params{clitext.ParamName: project.Name, clitext.ParamHost: host})
	return h.commitProjectChange(ctx, input, project, func(by state.Actor, now time.Time) error {
		return h.st.AddProjectHost(project.Name, host, by, now)
	}, text)
}

func (h *Handler) projectVisibilityRun(ctx context.Context, input contracts.Input) (contracts.Result, error) {
	project, err := h.projectManaged(ctx, input)
	if err != nil {
		return contracts.Result{}, err
	}
	visibility, err := h.projectVisibilityInput(input)
	if err != nil {
		return contracts.Result{}, err
	}
	text := h.text(clitext.ProjectVisibilitySet, clitext.Params{clitext.ParamName: project.Name, clitext.ParamVisibility: string(visibility)})
	return h.commitProjectChange(ctx, input, project, func(by state.Actor, now time.Time) error {
		return h.st.SetProjectVisibility(project.Name, visibility, by, now)
	}, text)
}

func (h *Handler) projectManaged(ctx context.Context, input contracts.Input) (state.Project, error) {
	project, err := h.projectArg(input)
	if err != nil {
		return state.Project{}, err
	}
	actor, err := h.actorOfCaller(ctx)
	if err != nil {
		return state.Project{}, h.projectFault(project.Name, err)
	}
	if adminErr := h.st.RequireProjectAdmin(project.Name, actor); adminErr != nil {
		return state.Project{}, h.projectFault(project.Name, adminErr)
	}
	return project, nil
}

func (h *Handler) checkProjectWriter(ctx context.Context, input contracts.Input) error {
	project, _ := input.Lookup(projectParam)
	if _, known := h.st.FindProject(project); !known {
		return nil
	}
	actor, err := h.actorOfCaller(ctx)
	if err != nil {
		return h.projectFault(project, err)
	}
	return h.projectFault(project, h.st.RequireProjectRole(project, actor, state.ProjectRoleWrite))
}

func (h *Handler) projectHostFor(input contracts.Input, requested string) (string, error) {
	project, _ := input.Lookup(projectParam)
	host, err := h.st.ProjectHostFor(project, requested)
	if err != nil {
		return "", h.projectFault(project, err)
	}
	return host, nil
}

func (h *Handler) commitProjectChange(ctx context.Context, input contracts.Input, project state.Project, change projectChange, text string) (contracts.Result, error) {
	actor, err := h.actorOfCaller(ctx)
	if err != nil {
		return contracts.Result{}, h.projectFault(project.Name, err)
	}
	saved := h.persisted(func() error { return change(actor, time.Now()) })
	if saved != nil {
		return contracts.Result{}, h.projectFault(project.Name, saved)
	}
	return h.projectReply(input, project, text)
}

func (h *Handler) projectFault(project string, err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, state.ErrProjectRole) {
		return h.failure(clitext.ProjectRoleTooLow, clitext.Params{clitext.ParamProject: project, clitext.ParamRole: h.roleLabel(requiredRole(err))}, err)
	}
	switch {
	case errors.Is(err, state.ErrNoProject):
		return &ProjectNotFoundError{Name: project}
	case errors.Is(err, state.ErrProjectNotMember):
		return h.failure(clitext.ProjectNotMember, clitext.Params{clitext.ParamProject: project}, err)
	case errors.Is(err, state.ErrProjectLastOwner):
		return h.failure(clitext.ProjectLastOwner, nil, state.ErrProjectLastOwner)
	case errors.Is(err, state.ErrProjectMemberUnknown):
		return h.failure(clitext.ProjectMemberUnknown, nil, state.ErrProjectMemberUnknown)
	case errors.Is(err, state.ErrProjectMemberListed):
		return h.failure(clitext.ProjectMemberListed, nil, state.ErrProjectMemberListed)
	case errors.Is(err, state.ErrUnknownHost):
		return h.failure(clitext.ProjectHostUnknown, nil, state.ErrUnknownHost)
	case errors.Is(err, state.ErrProjectHostUnknown):
		return h.failure(clitext.ProjectHostNotDeclared, clitext.Params{clitext.ParamProject: project}, err)
	case errors.Is(err, state.ErrRepoListed):
		return h.failure(clitext.ProjectRepoListed, nil, state.ErrRepoListed)
	case errors.Is(err, state.ErrElementUnknown):
		return h.failure(clitext.ProjectElementUnknown, nil, state.ErrElementUnknown)
	case errors.Is(err, state.ErrProjectConnectionListed):
		return h.failure(clitext.ProjectConnectionListed, nil, state.ErrProjectConnectionListed)
	case errors.Is(err, state.ErrProjectHostListed):
		return h.failure(clitext.ProjectHostListed, nil, state.ErrProjectHostListed)
	case errors.Is(err, state.ErrCallerUnlinked):
		return h.failure(clitext.ProjectCallerUnlinked, nil, state.ErrCallerUnlinked)
	case errors.Is(err, state.ErrProjectNotGoverned):
		return h.failure(clitext.ProjectNotGoverned, nil, state.ErrProjectNotGoverned)
	case errors.Is(err, state.ErrInviteExpired):
		return h.failure(clitext.ProjectInviteExpired, nil, state.ErrInviteExpired)
	case errors.Is(err, state.ErrInviteUnknown):
		return h.failure(clitext.ProjectInviteUnknown, nil, state.ErrInviteUnknown)
	}
	return h.failure(clitext.HostErrPersist, clitext.Params{clitext.ParamErr: err.Error()}, err)
}

func requiredRole(err error) state.ProjectRole {
	roleErr, ok := errors.AsType[*state.ProjectRoleError](err)
	if !ok {
		return ""
	}
	return roleErr.Required
}

func allowedParams[T ~string](values []T) clitext.Params {
	return clitext.Params{clitext.ParamAllowed: clitext.JoinWords(values, ", ")}
}

func (h *Handler) roleLabel(role state.ProjectRole) string {
	return h.text(clitext.ProjectRoleLabel(string(role)), nil)
}

func (h *Handler) requiredInput(input contracts.Input, field string, hint clitext.Key) (string, error) {
	value, _ := input.Lookup(field)
	if strings.TrimSpace(value) == "" {
		return "", &InvalidValueError{Field: field, Value: value, Hint: h.text(hint, nil)}
	}
	return value, nil
}

func (h *Handler) projectRoleInput(input contracts.Input) (state.ProjectRole, error) {
	text, _ := input.Lookup(roleInput)
	role, err := state.ParseProjectRole(text)
	if err != nil {
		return "", &InvalidValueError{Field: roleInput, Value: text, Hint: h.text(clitext.ProjectHintRole, allowedParams(state.ProjectRoles()))}
	}
	return role, nil
}

func (h *Handler) projectVisibilityInput(input contracts.Input) (state.Visibility, error) {
	text, _ := input.Lookup(visibilityInput)
	visibility, err := state.ParseVisibility(text)
	if err != nil {
		return "", &InvalidValueError{Field: visibilityInput, Value: text, Hint: h.text(clitext.ProjectHintVisibility, allowedParams(state.Visibilities()))}
	}
	return visibility, nil
}

func (h *Handler) visibleProjects(ctx context.Context) []state.Project {
	viewer := h.viewerOf(ctx)
	return slices.DeleteFunc(h.st.SnapshotProjects(), func(project state.Project) bool {
		return !h.st.ProjectVisibleTo(project.Name, viewer)
	})
}
