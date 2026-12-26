package sessionstore

import (
	"context"
	"errors"
	"fmt"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/fleet"
	"github.com/Herrscherd/herrscher/core/internal/projects"
	"github.com/Herrscherd/herrscher/core/internal/session/lifecycle"
	"github.com/Herrscherd/herrscher/core/internal/session/workplace"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

// HostChecker refuses a project a machine is not set up for.
type HostChecker interface {
	CheckProject(host, project string) error
}

// Projects says what the caller of a command may do with the projects of Records. Explain gives a refusal of a project the words of a person.
type Projects struct {
	Records Records
	Hosts   HostChecker
	Explain func(err error) error
}

func (p Projects) fault(project string, err error) error {
	return p.Explain(projects.Refused(project, err))
}

func (p Projects) actor(ctx context.Context) (authz.Actor, error) {
	return p.Records.Store.ActorOfPrincipal(contracts.PrincipalFrom(ctx))
}

// Named reports whether name can name a project.
func (p Projects) Named(name string) bool {
	return projects.ValidName(name)
}

// Caller returns who owns a session the caller creates.
func (p Projects) Caller(ctx context.Context) (lifecycle.Owner, error) {
	actor, err := p.actor(ctx)
	if err != nil {
		return lifecycle.Owner{}, err
	}
	return lifecycle.Owner{Person: actor.SessionOwner(), Guest: actor.Guest}, nil
}

// CheckWriter refuses a caller that may not write to project. A project nobody created yet is open to all.
func (p Projects) CheckWriter(ctx context.Context, project string) error {
	if _, known := p.Records.Store.FindProject(project); !known {
		return nil
	}
	actor, err := p.actor(ctx)
	if err != nil {
		return p.fault(project, err)
	}
	return p.fault(project, p.Records.Store.RequireProjectRole(project, actor, projects.RoleWrite))
}

// HostFor returns the machine a session of project runs on, empty for this one.
func (p Projects) HostFor(project, requested string) (string, error) {
	host, err := p.Records.Store.ProjectHostFor(project, requested)
	if err != nil {
		return "", p.fault(project, err)
	}
	if host == fleet.Local {
		host = ""
	}
	return host, p.CheckOn(host, project)
}

// CheckOn refuses a machine that does not run project.
func (p Projects) CheckOn(host, project string) error {
	if host != "" {
		return p.Hosts.CheckProject(host, project)
	}
	_, err := p.Records.Store.ProjectHostFor(project, fleet.Local)
	return p.fault(project, err)
}

// CheckSession refuses a caller that may not write to the project of session.
func (p Projects) CheckSession(ctx context.Context, session lifecycle.Session) error {
	actor, err := p.actor(ctx)
	if err != nil {
		return p.fault(session.Project, err)
	}
	return p.requireSession(session, actor)
}

func (p Projects) requireSession(session lifecycle.Session, actor authz.Actor) error {
	return p.fault(session.Project, p.Records.Store.RequireSessionProjectRole(session.Name, actor, projects.RoleWrite))
}

// CheckMove refuses a project that does not hold the repository of session, and a caller that may not write to both projects.
func (p Projects) CheckMove(ctx context.Context, session lifecycle.Session, project string) error {
	actor, err := p.actor(ctx)
	if err != nil {
		return p.fault(project, err)
	}
	target, known := p.Records.Store.FindProject(project)
	switch {
	case !known && !actor.Linked():
		return p.fault(project, fmt.Errorf("%w: %q", authz.ErrCallerUnlinked, actor.Principal))
	case !known:
		return &projects.NotFoundError{Name: project}
	case len(target.Repos) == 0:
		return &projects.NoRepoError{Name: project}
	}
	if refusal := target.RequireRepo(session.Repository); refusal != nil {
		return refusal
	}
	if refusal := p.requireSession(session, actor); refusal != nil {
		return refusal
	}
	return p.fault(project, p.Records.Store.RequireProjectRole(project, actor, projects.RoleWrite))
}

// CheckJoin refuses a project the caller may not write to as if it did not exist.
func (p Projects) CheckJoin(ctx context.Context, project string) error {
	actor, err := p.actor(ctx)
	if err != nil {
		return p.fault(project, err)
	}
	if p.Records.Store.RequireProjectRole(project, actor, projects.RoleWrite) != nil {
		return &projects.NotFoundError{Name: project}
	}
	return nil
}

// Move records the project of session, and reports whether it changed.
func (p Projects) Move(ctx context.Context, session lifecycle.Session, project string) (bool, error) {
	actor, err := p.actor(ctx)
	if err != nil {
		return false, p.fault(project, err)
	}
	changed := false
	err = p.Records.write(func() error {
		moved, moveErr := p.Records.Store.SetSessionProject(session.Name, project, session.Repository, actor)
		changed = moved
		return moveErr
	})
	return changed, p.fault(project, err)
}

// Attach records the project and the folder of a session that had none. It returns the session as it was, and what records it back.
func (p Projects) Attach(ctx context.Context, session string, placed workplace.Placed) (lifecycle.Session, func() error, error) {
	actor, err := p.actor(ctx)
	if err != nil {
		return lifecycle.Session{}, nil, p.fault(placed.Project, err)
	}
	var previous state.Session
	refusal := p.Records.write(func() error {
		before, attachErr := p.Records.Store.AttachSessionProject(session, placed.Project, placed.Repository, placed.Folder, placed.Base, actor)
		previous = before
		return attachErr
	})
	if refusal != nil {
		return lifecycle.Session{}, nil, p.attachFault(placed, refusal)
	}
	restore := func() error {
		return p.Records.write(func() error { return p.Records.Store.RestoreSession(previous) })
	}
	return SessionOf(previous), restore, nil
}

func (p Projects) attachFault(placed workplace.Placed, err error) error {
	if taken, belongs := errors.AsType[*state.SessionHasProjectError](err); belongs {
		return &lifecycle.HasProjectError{Session: taken.Session, Project: taken.Project}
	}
	if errors.Is(err, projects.ErrRepoNotInProject) {
		return &projects.RepoNotInProjectError{Repo: placed.Repository, Project: placed.Project}
	}
	return p.fault(placed.Project, err)
}
