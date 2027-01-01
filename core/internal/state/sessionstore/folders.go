package sessionstore

import (
	"context"
	"errors"

	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/agent/provision"
	"github.com/Herrscherd/herrscher/core/internal/session/lifecycle"
)

// AgentProfiles reads what an agent sets for its sessions, and the persona it gives them.
type AgentProfiles interface {
	Get(name string) (agent.Agent, bool)
	Soul(name string) (string, error)
}

// Agents gives the settings of the agents to the life of the sessions, and says who may make them work.
type Agents struct {
	Profiles AgentProfiles
	Belongs  agent.InOrganisation
}

// Require refuses person the use of the agent called name when its visibility excludes them. An empty name needs no agent, and an agent that does not exist is refused by the sessions that name it.
func (a Agents) Require(person, name string) error {
	if name == "" {
		return nil
	}
	known, found := a.Profiles.Get(name)
	if !found {
		return nil
	}
	return agent.MayUse(person, known, a.Belongs)
}

// Profile returns what the agent named name sets for its sessions.
func (a Agents) Profile(name string) (lifecycle.Profile, bool) {
	known, found := a.Profiles.Get(name)
	return profileOf(known), found
}

// SoulFingerprint returns the fingerprint of the persona the agent named name holds now.
func (a Agents) SoulFingerprint(name string) (string, error) {
	soul, err := a.Profiles.Soul(name)
	return agent.SoulFingerprint(soul), err
}

func profileOf(known agent.Agent) lifecycle.Profile {
	return lifecycle.Profile{Host: known.Host, Backend: known.Backend, Cmd: known.Cmd, SessionCost: known.SessionCostBudget}
}

// Folders writes what the backend of a session reads in its folder.
type Folders struct {
	Desk *provision.Desk
}

// Provision writes the folder of a session that is being created.
func (f Folders) Provision(ctx context.Context, asked lifecycle.Provisioning) (lifecycle.Provisioned, error) {
	outcome, err := f.Desk.Provision(ctx, provision.Request{
		Session: provision.Session{
			Name:     asked.Session,
			Agent:    asked.Agent,
			Parent:   asked.Parent,
			Host:     asked.Host,
			Folder:   asked.Folder,
			Language: asked.Language,
		},
		AsksApprovals: asked.AsksApprovals,
		Launch: func(ctx context.Context, profile agent.Agent) (provision.Launch, error) {
			launched, launchErr := asked.Launch(ctx, profileOf(profile))
			return provision.Launch(launched), launchErr
		},
	})
	selection := outcome.Selection
	servers := lifecycle.ServerChoice{Applied: selection.Applied, Role: selection.Role, Kept: selection.Kept, Dropped: selection.Dropped}
	return lifecycle.Provisioned{Servers: servers, HookErr: outcome.HookErr, SoulFingerprint: outcome.SoulFingerprint}, err
}

// Refresh writes the folder of a recorded session again.
func (f Folders) Refresh(ctx context.Context, session string) error {
	err := f.Desk.Refresh(ctx, session)
	if agent.IsFileRefusal(err) {
		return &unwrittenFolderError{kind: lifecycle.ErrFileRefused, cause: err}
	}
	if _, undeclared := errors.AsType[*agent.UnknownBackendError](err); undeclared {
		return &unwrittenFolderError{kind: lifecycle.ErrBackendUndeclared, cause: err}
	}
	return err
}

type unwrittenFolderError struct {
	kind  error
	cause error
}

func (e *unwrittenFolderError) Error() string {
	return e.cause.Error()
}

func (e *unwrittenFolderError) Unwrap() []error {
	return []error{e.kind, e.cause}
}
