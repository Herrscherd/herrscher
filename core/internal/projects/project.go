// Package projects holds the projects: the repositories they group, who belongs to them with which role, and who may see what they hold.
package projects

import (
	"fmt"
	"slices"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/authz"
)

// Project is a named group of repository directories under the workspace root. A project with no member is open to everyone.
type Project struct {
	ID          string     `json:"id,omitempty"`
	Name        string     `json:"name"`
	Abbrev      Abbrev     `json:"abbrev,omitzero"`
	Repos       []string   `json:"repos"`
	Members     []Member   `json:"members,omitempty"`
	Hosts       []string   `json:"hosts,omitempty"`
	Visibility  Visibility `json:"visibility,omitempty"`
	Connections []string   `json:"connections,omitempty"`
	Elements    []Element  `json:"elements,omitempty"`
	Journal     []Change   `json:"journal,omitempty"`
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

// AddRepo adds a repository to the project.
func (p *Project) AddRepo(repo string) error {
	if slices.Contains(p.Repos, repo) {
		return fmt.Errorf("%w: %q in %q", ErrRepoListed, repo, p.Name)
	}
	p.Repos = append(p.Repos, repo)
	return nil
}

// RemoveRepo drops a repository from the project.
func (p *Project) RemoveRepo(repo string) error {
	position := slices.Index(p.Repos, repo)
	if position < 0 {
		return fmt.Errorf("%w: %q from %q", ErrRepoNotListed, repo, p.Name)
	}
	p.Repos = slices.Delete(p.Repos, position, position+1)
	return nil
}

// RequireRepo reports ErrRepoNotInProject unless the project holds the repository.
func (p *Project) RequireRepo(repo string) error {
	if !slices.Contains(p.Repos, repo) {
		return fmt.Errorf("%w: %q in %q", ErrRepoNotInProject, repo, p.Name)
	}
	return nil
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
