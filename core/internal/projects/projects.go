package projects

import (
	"context"
	"slices"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/organisation"
	"github.com/Herrscherd/herrscher/core/internal/worktreerules"
)

const inviteLife = 24 * time.Hour

// Reader finds the projects and says who may see and administer them. ElementVisibleTo reads an element for a person, or for the holder of the token of a public one.
type Reader interface {
	SnapshotProjects() []Project
	FindProject(name string) (Project, bool)
	RequireProjectAdmin(project string, actor authz.Actor) error
	ProjectVisibleTo(project, person string) bool
	ElementVisibleTo(project string, kind ElementKind, ref, person, token string) bool
}

// Writer records the changes of the projects, each made in the name of an actor. SetProjectElementVisibility returns the token of the element, empty unless it is public.
type Writer interface {
	AddProject(project Project) error
	SetProjectAbbrev(project string, abbrev Abbrev, actor authz.Actor, now time.Time) error
	SetProjectWorktreeRules(project string, update worktreerules.Update, actor authz.Actor, now time.Time) error
	AddProjectRepo(project, repo string, actor authz.Actor) error
	RemoveProjectRepo(project, repo string, actor authz.Actor) error
	AddProjectMember(project, member string, role Role, actor authz.Actor, now time.Time) error
	RemoveProjectMember(project, member string, actor authz.Actor, now time.Time) error
	SetProjectMemberRole(project, member string, role Role, actor authz.Actor, now time.Time) error
	AddProjectHost(project, host string, actor authz.Actor, now time.Time) error
	SetProjectVisibility(project string, visibility Visibility, actor authz.Actor, now time.Time) error
	SetProjectElementVisibility(project string, kind ElementKind, ref string, visibility Visibility, actor authz.Actor, now time.Time) (string, error)
}

// Invitations keeps the invitations to a project by the digest of their token. Accepting and revoking one return the name of its project.
type Invitations interface {
	IssueProjectInvite(project string, role Role, issuer authz.Actor, digest string, expires, now time.Time) error
	AcceptProjectInvite(digest string, joiner authz.Actor, now time.Time) (string, Role, error)
	RevokeProjectInvite(digest string, actor authz.Actor) (string, error)
}

// Store keeps the projects and their invitations. Its refusals are those of this package, and those of an invitation.
type Store interface {
	Reader
	Writer
	Invitations
}

// Needs is everything the projects are run with. Acting is who the caller acts as. CheckedOut reports whether the workspace has a directory for a repository. Save runs a write the daemon waits for before it stops.
type Needs struct {
	Store      Store
	Acting     func(ctx context.Context) (authz.Actor, error)
	CheckedOut func(repo string) bool
	Save       func(write func() error) error
	Now        func() time.Time
}

// Projects runs what a person asks of a project, under the role they hold in it. Each change answers with the project as it stands after it, and what did not happen is a RefusalError.
type Projects struct {
	needs Needs
}

// New returns the projects run with needs.
func New(needs Needs) *Projects {
	return &Projects{needs: needs}
}

// Visible lists the projects the caller may see, each with the repositories they may see.
func (p *Projects) Visible(ctx context.Context) []Project {
	viewer := p.viewer(ctx)
	var visible []Project
	recorded := p.needs.Store.SnapshotProjects()
	for index := range recorded {
		if p.needs.Store.ProjectVisibleTo(recorded[index].Name, viewer) {
			visible = append(visible, p.seenBy(viewer, recorded[index]))
		}
	}
	return visible
}

// Show returns a project with the repositories the caller may see. A project they may not see is reported as unknown.
func (p *Projects) Show(ctx context.Context, name string) (Project, error) {
	viewer := p.viewer(ctx)
	project, found := p.needs.Store.FindProject(name)
	if !found || !p.needs.Store.ProjectVisibleTo(name, viewer) {
		return Project{}, Refused(name, ErrUnknown)
	}
	return p.seenBy(viewer, project), nil
}

// Create registers a project that holds nothing yet.
func (p *Projects) Create(name string) (Project, error) {
	return p.save(name, func() error {
		return p.needs.Store.AddProject(Project{Name: name, Repos: []string{}})
	})
}

// SetAbbrev gives the project an abbreviation, or takes it back to the derived one when abbrev is empty.
func (p *Projects) SetAbbrev(ctx context.Context, name string, abbrev Abbrev) (Project, error) {
	return p.change(ctx, name, func(actor authz.Actor) error {
		return p.needs.Store.SetProjectAbbrev(name, abbrev, actor, p.needs.Now())
	})
}

// SetWorktreeRules changes the worktree rules of the project. The rules it names are checked whole before any is kept.
func (p *Projects) SetWorktreeRules(ctx context.Context, name string, update worktreerules.Update) (Project, error) {
	return p.change(ctx, name, func(actor authz.Actor) error {
		return p.needs.Store.SetProjectWorktreeRules(name, update, actor, p.needs.Now())
	})
}

// AddRepo adds to the project a repository the workspace has a directory for.
func (p *Projects) AddRepo(ctx context.Context, name, repo string) (Project, error) {
	actor, err := p.administrator(ctx, name)
	if err != nil {
		return Project{}, err
	}
	if !p.needs.CheckedOut(repo) {
		return Project{}, Refused(name, &RepoNotFoundError{Name: repo})
	}
	return p.save(name, func() error {
		return p.needs.Store.AddProjectRepo(name, repo, actor)
	})
}

// RemoveRepo drops a repository from the project.
func (p *Projects) RemoveRepo(ctx context.Context, name, repo string) (Project, error) {
	return p.change(ctx, name, func(actor authz.Actor) error {
		return p.needs.Store.RemoveProjectRepo(name, repo, actor)
	})
}

// AddMember gives a person or an organisation a role in the project.
func (p *Projects) AddMember(ctx context.Context, name, member string, role Role) (Project, error) {
	return p.change(ctx, name, func(actor authz.Actor) error {
		return p.needs.Store.AddProjectMember(name, member, role, actor, p.needs.Now())
	})
}

// RemoveMember takes a person or an organisation out of the project.
func (p *Projects) RemoveMember(ctx context.Context, name, member string) (Project, error) {
	return p.change(ctx, name, func(actor authz.Actor) error {
		return p.needs.Store.RemoveProjectMember(name, member, actor, p.needs.Now())
	})
}

// SetMemberRole changes the role of a member of the project.
func (p *Projects) SetMemberRole(ctx context.Context, name, member string, role Role) (Project, error) {
	return p.change(ctx, name, func(actor authz.Actor) error {
		return p.needs.Store.SetProjectMemberRole(name, member, role, actor, p.needs.Now())
	})
}

// AddHost declares a registered host the project lives on.
func (p *Projects) AddHost(ctx context.Context, name, host string) (Project, error) {
	return p.change(ctx, name, func(actor authz.Actor) error {
		return p.needs.Store.AddProjectHost(name, host, actor, p.needs.Now())
	})
}

// SetVisibility sets who may see the project beyond its members.
func (p *Projects) SetVisibility(ctx context.Context, name string, visibility Visibility) (Project, error) {
	return p.change(ctx, name, func(actor authz.Actor) error {
		return p.needs.Store.SetProjectVisibility(name, visibility, actor, p.needs.Now())
	})
}

// SetElementVisibility sets who may see one element of the project. It returns the token that opens the element, empty unless it is public.
func (p *Projects) SetElementVisibility(ctx context.Context, name string, kind ElementKind, ref string, visibility Visibility) (Project, string, error) {
	var token string
	project, err := p.change(ctx, name, func(actor authz.Actor) error {
		issued, err := p.needs.Store.SetProjectElementVisibility(name, kind, ref, visibility, actor, p.needs.Now())
		token = issued
		return err
	})
	if err != nil {
		return Project{}, "", err
	}
	return project, token, nil
}

// Invitation is an invitation just issued. The token is shown once and never kept.
type Invitation struct {
	Token   string
	Expires time.Time
}

// Invite issues an invitation to join the project with the role.
func (p *Projects) Invite(ctx context.Context, name string, role Role) (Project, Invitation, error) {
	token, err := organisation.NewInviteToken()
	if err != nil {
		return Project{}, Invitation{}, Refused(name, err)
	}
	now := p.needs.Now()
	expires := now.Add(inviteLife)
	project, err := p.change(ctx, name, func(actor authz.Actor) error {
		return p.needs.Store.IssueProjectInvite(name, role, actor, organisation.InviteDigest(token), expires, now)
	})
	if err != nil {
		return Project{}, Invitation{}, err
	}
	return project, Invitation{Token: token, Expires: expires}, nil
}

// Join spends an invitation and returns the project the caller joined and the role they hold in it.
func (p *Projects) Join(ctx context.Context, token string) (string, Role, error) {
	joiner, err := p.needs.Acting(ctx)
	if err != nil {
		return "", "", Refused("", err)
	}
	var name string
	var role Role
	err = p.needs.Save(func() error {
		var refused error
		name, role, refused = p.needs.Store.AcceptProjectInvite(organisation.InviteDigest(token), joiner, p.needs.Now())
		return refused
	})
	return name, role, Refused("", err)
}

// RevokeInvite drops an unused invitation and returns the project it led to.
func (p *Projects) RevokeInvite(ctx context.Context, token string) (string, error) {
	actor, err := p.needs.Acting(ctx)
	if err != nil {
		return "", Refused("", err)
	}
	var name string
	err = p.needs.Save(func() error {
		var refused error
		name, refused = p.needs.Store.RevokeProjectInvite(organisation.InviteDigest(token), actor)
		return refused
	})
	return name, Refused("", err)
}

func (p *Projects) change(ctx context.Context, name string, write func(actor authz.Actor) error) (Project, error) {
	actor, err := p.administrator(ctx, name)
	if err != nil {
		return Project{}, err
	}
	return p.save(name, func() error { return write(actor) })
}

func (p *Projects) save(name string, write func() error) (Project, error) {
	if err := p.needs.Save(write); err != nil {
		return Project{}, Refused(name, err)
	}
	project, found := p.needs.Store.FindProject(name)
	if !found {
		return Project{}, Refused(name, ErrUnknown)
	}
	return project, nil
}

func (p *Projects) administrator(ctx context.Context, name string) (authz.Actor, error) {
	actor, err := p.needs.Acting(ctx)
	if err == nil {
		err = p.needs.Store.RequireProjectAdmin(name, actor)
	}
	if err == nil {
		return actor, nil
	}
	if !p.needs.Store.ProjectVisibleTo(name, actor.Person) {
		return authz.Actor{}, Refused(name, ErrUnknown)
	}
	return authz.Actor{}, Refused(name, err)
}

func (p *Projects) viewer(ctx context.Context) string {
	actor, err := p.needs.Acting(ctx)
	if err != nil {
		return ""
	}
	return actor.Person
}

func (p *Projects) seenBy(viewer string, project Project) Project {
	seen := Project{ID: project.ID, Name: project.Name, Abbrev: project.Abbrev, Visibility: project.Visibility, Worktree: project.Worktree.Clone()}
	seen.Repos = slices.DeleteFunc(slices.Clone(project.Repos), func(repo string) bool {
		return !p.needs.Store.ElementVisibleTo(project.Name, ElementRepo, repo, viewer, "")
	})
	return seen
}
