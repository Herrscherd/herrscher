// Package projects holds the projects: the repositories they group, who belongs to them with which role, and who may see what they hold.
package projects

import (
	"fmt"
	"path/filepath"
	"regexp"
	"slices"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/worktreerules"
)

// Project is a named group of repository directories under the workspace root. A project with no member is open to everyone.
type Project struct {
	ID          string              `json:"id,omitempty"`
	Name        string              `json:"name"`
	Abbrev      Abbrev              `json:"abbrev,omitzero"`
	Repos       []string            `json:"repos"`
	Members     []Member            `json:"members,omitempty"`
	Hosts       []string            `json:"hosts,omitempty"`
	Visibility  Visibility          `json:"visibility,omitempty"`
	Connections []string            `json:"connections,omitempty"`
	Elements    []Element           `json:"elements,omitempty"`
	Worktree    worktreerules.Rules `json:"worktree,omitzero"`
	Journal     []Change            `json:"journal,omitempty"`
}

var nameForm = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,127}$`)

// ValidName reports whether name can name a project, or a repository directory of the workspace.
func ValidName(name string) bool {
	return nameForm.MatchString(name)
}

// RepoDirectory returns the directory of a repository under the workspace root, or the root itself when either is empty.
func RepoDirectory(root, repo string) string {
	if root == "" || repo == "" {
		return root
	}
	return filepath.Join(root, repo)
}

// Governed reports whether the project has members, whose roles then say who may do what.
func (p *Project) Governed() bool {
	return len(p.Members) > 0
}

// Clone returns a copy of the project that shares nothing with it.
func (p *Project) Clone() Project {
	return Project{
		ID:          p.ID,
		Name:        p.Name,
		Abbrev:      p.Abbrev,
		Repos:       append([]string(nil), p.Repos...),
		Members:     append([]Member(nil), p.Members...),
		Hosts:       append([]string(nil), p.Hosts...),
		Visibility:  p.Visibility,
		Connections: append([]string(nil), p.Connections...),
		Elements:    append([]Element(nil), p.Elements...),
		Worktree:    p.Worktree.Clone(),
		Journal:     append([]Change(nil), p.Journal...),
	}
}

// Project change actions recorded in the journal.
const (
	ActionMemberAdded   = "member.added"
	ActionMemberRemoved = "member.removed"
	ActionMemberRole    = "member.role"
	ActionHostAdded     = "host.added"
	ActionVisibility    = "visibility"
	ActionConnection    = "connection.attached"
	ActionElement       = "element.visibility"
	ActionAbbrev        = "abbrev"
	ActionWorktreeRules = "worktree.rules"
)

// Change is one entry of a project's journal: who changed what, and when.
type Change struct {
	At      time.Time `json:"at"`
	By      string    `json:"by"`
	Action  string    `json:"action"`
	Subject string    `json:"subject"`
	Role    Role      `json:"role,omitempty"`
}

func (p *Project) record(now time.Time, actor authz.Actor, action, subject string, role Role) {
	p.Journal = append(p.Journal, Change{At: now, By: actor.Label(), Action: action, Subject: subject, Role: role})
}

// SetWorktreeRules applies the change of the worktree rules of the project, refusing it whole when one of its values is invalid.
func (p *Project) SetWorktreeRules(update worktreerules.Update, actor authz.Actor, now time.Time) error {
	rules, err := p.Worktree.Updated(update)
	if err != nil {
		return err
	}
	p.Worktree = rules
	p.record(now, actor, ActionWorktreeRules, "", "")
	return nil
}

// AddRepo adds a repository to the project.
func (p *Project) AddRepo(repo string) error {
	if slices.Contains(p.Repos, repo) {
		return &RepoListedError{Repo: repo, Project: p.Name}
	}
	p.Repos = append(p.Repos, repo)
	return nil
}

// RemoveRepo drops a repository from the project.
func (p *Project) RemoveRepo(repo string) error {
	if err := p.RequireRepo(repo); err != nil {
		return err
	}
	p.Repos = slices.DeleteFunc(p.Repos, func(listed string) bool { return listed == repo })
	return nil
}

// RequireRepo reports a RepoNotInProjectError unless the project holds the repository.
func (p *Project) RequireRepo(repo string) error {
	if !slices.Contains(p.Repos, repo) {
		return &RepoNotInProjectError{Repo: repo, Project: p.Name}
	}
	return nil
}

// Repository returns the repository of the project to work on: asked when the project holds it, its only one when none is asked for.
func (p *Project) Repository(asked string) (string, error) {
	switch {
	case len(p.Repos) == 0:
		return "", &NoRepoError{Name: p.Name}
	case asked != "":
		if err := p.RequireRepo(asked); err != nil {
			return "", err
		}
		return asked, nil
	case len(p.Repos) == 1:
		return p.Repos[0], nil
	}
	return "", &RepoAmbiguousError{Project: p.Name, Repos: p.Repos}
}

// AddHost declares a host the project lives on.
func (p *Project) AddHost(host string, actor authz.Actor, now time.Time) error {
	if slices.Contains(p.Hosts, host) {
		return fmt.Errorf("%w: %q for %q", ErrHostListed, host, p.Name)
	}
	p.Hosts = append(p.Hosts, host)
	p.record(now, actor, ActionHostAdded, host, "")
	return nil
}

// HostFor returns the host a session in the project runs on. An empty request takes the project's first host. A project that names no host accepts any request.
func (p *Project) HostFor(requested string) (string, error) {
	switch {
	case len(p.Hosts) == 0:
		return requested, nil
	case requested == "":
		return p.Hosts[0], nil
	case slices.Contains(p.Hosts, requested):
		return requested, nil
	}
	return "", fmt.Errorf("%w: %q for %q", ErrHostUnknown, requested, p.Name)
}

// AttachConnection attaches a connection to the project. The connection keeps its owner.
func (p *Project) AttachConnection(connection string, actor authz.Actor, now time.Time) error {
	if slices.Contains(p.Connections, connection) {
		return fmt.Errorf("%w: %q in %q", ErrConnectionListed, connection, p.Name)
	}
	p.Connections = append(p.Connections, connection)
	p.record(now, actor, ActionConnection, connection, "")
	return nil
}
