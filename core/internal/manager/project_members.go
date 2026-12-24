package manager

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/organisation"
	"github.com/Herrscherd/herrscher/core/internal/projects"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const (
	memberInput     = "member"
	roleInput       = "role"
	hostInput       = "host"
	visibilityInput = "visibility"
)

type projectChange func(by authz.Actor, now time.Time) error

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
	return h.commitProjectChange(ctx, input, project, func(by authz.Actor, now time.Time) error {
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
	return h.commitProjectChange(ctx, input, project, func(by authz.Actor, now time.Time) error {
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
	return h.commitProjectChange(ctx, input, project, func(by authz.Actor, now time.Time) error {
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
	return h.commitProjectChange(ctx, input, project, func(by authz.Actor, now time.Time) error {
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
	return h.commitProjectChange(ctx, input, project, func(by authz.Actor, now time.Time) error {
		return h.st.SetProjectVisibility(project.Name, visibility, by, now)
	}, text)
}

func (h *Handler) projectManaged(ctx context.Context, input contracts.Input) (projects.Project, error) {
	project, err := h.projectArg(input)
	if err != nil {
		return projects.Project{}, err
	}
	actor, err := h.actorOfCaller(ctx)
	if err != nil {
		return projects.Project{}, h.projectFault(project.Name, err)
	}
	if adminErr := h.st.RequireProjectAdmin(project.Name, actor); adminErr != nil {
		return projects.Project{}, h.projectFault(project.Name, adminErr)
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
	return h.projectFault(project, h.st.RequireProjectRole(project, actor, projects.RoleWrite))
}

func (h *Handler) projectHostFor(input contracts.Input, requested string) (string, error) {
	project, _ := input.Lookup(projectParam)
	host, err := h.st.ProjectHostFor(project, requested)
	if err != nil {
		return "", h.projectFault(project, err)
	}
	return host, nil
}

func (h *Handler) commitProjectChange(ctx context.Context, _ contracts.Input, project projects.Project, change projectChange, text string) (contracts.Result, error) {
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
		{projects.ErrNotMember, clitext.ProjectNotMember, true},
		{projects.ErrLastOwner, clitext.ProjectLastOwner, false},
		{projects.ErrMemberUnknown, clitext.ProjectMemberUnknown, false},
		{projects.ErrMemberListed, clitext.ProjectMemberListed, false},
		{state.ErrUnknownHost, clitext.ProjectHostUnknown, false},
		{projects.ErrHostUnknown, clitext.ProjectHostNotDeclared, true},
		{projects.ErrRepoListed, clitext.ProjectRepoListed, false},
		{projects.ErrElementUnknown, clitext.ProjectElementUnknown, false},
		{projects.ErrConnectionListed, clitext.ProjectConnectionListed, false},
		{projects.ErrHostListed, clitext.ProjectHostListed, false},
		{authz.ErrCallerUnlinked, clitext.ProjectCallerUnlinked, false},
		{projects.ErrNotGoverned, clitext.ProjectNotGoverned, false},
		{organisation.ErrInviteExpired, clitext.ProjectInviteExpired, false},
		{organisation.ErrInviteUnknown, clitext.ProjectInviteUnknown, false},
	}
}

func (h *Handler) projectFault(project string, err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, projects.ErrRole) {
		return h.failure(clitext.ProjectRoleTooLow, clitext.Params{clitext.ParamProject: project, clitext.ParamRole: h.roleLabel(requiredRole(err))}, err)
	}
	if errors.Is(err, projects.ErrUnknown) {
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

func requiredRole(err error) projects.Role {
	roleErr, ok := errors.AsType[*projects.RoleError](err)
	if !ok {
		return ""
	}
	return roleErr.Required
}

func allowedParams[T ~string](values []T) clitext.Params {
	return clitext.Params{clitext.ParamAllowed: clitext.JoinWords(values, ", ")}
}

func (h *Handler) roleLabel(role projects.Role) string {
	return h.text(projectRoleLabelKey(role), nil)
}

func projectRoleLabelKey(role projects.Role) clitext.Key {
	switch role {
	case projects.RoleAdmin:
		return clitext.ProjectRoleLabelAdmin
	case projects.RoleWrite:
		return clitext.ProjectRoleLabelWrite
	case projects.RoleRead:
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

func (h *Handler) projectRoleInput(input contracts.Input) (projects.Role, error) {
	text, _ := input.Lookup(roleInput)
	role, err := projects.ParseRole(text)
	if err != nil {
		return "", &InvalidValueError{Field: roleInput, Value: text, Hint: h.text(clitext.ProjectHintRole, allowedParams(projects.Roles()))}
	}
	return role, nil
}

func (h *Handler) projectVisibilityInput(input contracts.Input) (projects.Visibility, error) {
	text, _ := input.Lookup(visibilityInput)
	visibility, err := projects.ParseVisibility(text)
	if err != nil {
		return "", &InvalidValueError{Field: visibilityInput, Value: text, Hint: h.text(clitext.ProjectHintVisibility, allowedParams(projects.Visibilities()))}
	}
	return visibility, nil
}

func (h *Handler) visibleProjects(ctx context.Context) []projects.Project {
	viewer := h.viewerOf(ctx)
	return slices.DeleteFunc(h.st.SnapshotProjects(), func(project projects.Project) bool {
		return !h.st.ProjectVisibleTo(project.Name, viewer)
	})
}
