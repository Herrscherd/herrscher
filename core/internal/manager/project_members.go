package manager

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/organisation"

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

func (h *Handler) commitProjectChange(ctx context.Context, _ contracts.Input, project state.Project, change projectChange, text string) (contracts.Result, error) {
	actor, err := h.actorOfCaller(ctx)
	if err != nil {
		return contracts.Result{}, h.projectFault(project.Name, err)
	}
	saved := h.persisted(func() error { return change(actor, time.Now()) })
	if saved != nil {
		return contracts.Result{}, h.projectFault(project.Name, saved)
	}
	return h.projectReply(project, text)
}

type projectFaultRow struct {
	sentinel    error
	key         clitext.Key
	withProject bool
}

func projectFaultRows() []projectFaultRow {
	return []projectFaultRow{
		{state.ErrProjectNotMember, clitext.ProjectNotMember, true},
		{state.ErrProjectLastOwner, clitext.ProjectLastOwner, false},
		{state.ErrProjectMemberUnknown, clitext.ProjectMemberUnknown, false},
		{state.ErrProjectMemberListed, clitext.ProjectMemberListed, false},
		{state.ErrUnknownHost, clitext.ProjectHostUnknown, false},
		{state.ErrProjectHostUnknown, clitext.ProjectHostNotDeclared, true},
		{state.ErrRepoListed, clitext.ProjectRepoListed, false},
		{state.ErrElementUnknown, clitext.ProjectElementUnknown, false},
		{state.ErrProjectConnectionListed, clitext.ProjectConnectionListed, false},
		{state.ErrProjectHostListed, clitext.ProjectHostListed, false},
		{state.ErrCallerUnlinked, clitext.ProjectCallerUnlinked, false},
		{state.ErrProjectNotGoverned, clitext.ProjectNotGoverned, false},
		{organisation.ErrInviteExpired, clitext.ProjectInviteExpired, false},
		{organisation.ErrInviteUnknown, clitext.ProjectInviteUnknown, false},
	}
}

func (h *Handler) projectFault(project string, err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, state.ErrProjectRole) {
		return h.failure(clitext.ProjectRoleTooLow, clitext.Params{clitext.ParamProject: project, clitext.ParamRole: h.roleLabel(requiredRole(err))}, err)
	}
	if errors.Is(err, state.ErrNoProject) {
		return &ProjectNotFoundError{Name: project}
	}
	for _, row := range projectFaultRows() {
		if !errors.Is(err, row.sentinel) {
			continue
		}
		var params clitext.Params
		if row.withProject {
			params = clitext.Params{clitext.ParamProject: project}
		}
		return h.failure(row.key, params, err)
	}
	return h.causedBy(clitext.HostErrPersist, clitext.Params{}, err)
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
	return h.text(projectRoleLabelKey(role), nil)
}

func projectRoleLabelKey(role state.ProjectRole) clitext.Key {
	switch role {
	case state.ProjectRoleAdmin:
		return clitext.ProjectRoleLabelAdmin
	case state.ProjectRoleWrite:
		return clitext.ProjectRoleLabelWrite
	case state.ProjectRoleRead:
		return clitext.ProjectRoleLabelRead
	}
	return ""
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
