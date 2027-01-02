// Package provisionview gives the recorded sessions and the MCP sets as the folders of the sessions are written from them.
package provisionview

import (
	"context"

	"github.com/Herrscherd/herrscher/core/internal/agent/provision"
	"github.com/Herrscherd/herrscher/core/internal/session/launch"
	"github.com/Herrscherd/herrscher/core/internal/session/roster"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

// Vendors names the backend a session starts.
type Vendors interface {
	Vendor(ctx context.Context, runtime launch.Runtime) (string, error)
}

// Sessions reads the sessions of Store. Gated tells whether a backend lets the approvals of its sessions be hooked.
type Sessions struct {
	Store   *state.State
	Vendors Vendors
	Gated   func(vendor string) bool
}

// Find returns the session named name.
func (s Sessions) Find(name string) (provision.Session, error) {
	recorded, found := s.Store.FindSession(name)
	if !found {
		return provision.Session{}, &roster.NotFoundError{Name: name}
	}
	return sessionOf(recorded), nil
}

// All returns every recorded session.
func (s Sessions) All() []provision.Session {
	recorded := s.Store.SnapshotSessions()
	sessions := make([]provision.Session, 0, len(recorded))
	for idx := range recorded {
		sessions = append(sessions, sessionOf(recorded[idx]))
	}
	return sessions
}

func sessionOf(recorded state.Session) provision.Session {
	return provision.Session{Name: recorded.Name, Agent: recorded.Agent, Parent: recorded.Parent, Host: recorded.Host, Folder: recorded.Worktree, Language: recorded.Language}
}

// Launch returns what the session named name starts.
func (s Sessions) Launch(ctx context.Context, name string) (provision.Launch, error) {
	recorded, found := s.Store.FindSession(name)
	if !found {
		return provision.Launch{}, &roster.NotFoundError{Name: name}
	}
	kind, err := s.Vendors.Vendor(ctx, launch.Runtime{Cmd: recorded.Cmd, Backend: recorded.Backend, Agent: recorded.Agent, Vendor: recorded.Vendor, Model: recorded.ModelID})
	if err != nil {
		return provision.Launch{}, err
	}
	return provision.Launch{Kind: kind, Gated: recorded.Approvals != "" && s.Gated(recorded.Vendor)}, nil
}

// ActiveMCPNames returns the MCP servers of a session of agentName started by parent.
func (s Sessions) ActiveMCPNames(agentName, parent, session string) []string {
	return s.Store.ActiveMCPNames(agentName, parent, session)
}

// MCPAlwaysLoaded returns the names of the servers whose tools load from the start.
func (s Sessions) MCPAlwaysLoaded() []string {
	return s.Store.MCPAlwaysLoaded()
}

// SelfToolsCut tells whether the session named name has cut the herrscher tools of its own.
func (s Sessions) SelfToolsCut(name string) bool {
	return s.Store.SelfToolsCut(name)
}

// CaptureMCPUse returns what puts the MCP sets back as they are now.
func (s Sessions) CaptureMCPUse() func() error {
	previous := s.Store.CaptureMCPUse()
	return func() error { return s.Store.RestoreMCPUse(previous) }
}

// MarkMCPPending records the sessions whose folders are about to be written again.
func (s Sessions) MarkMCPPending(names []string) error {
	return s.Store.MarkMCPPending(names)
}

// ClearMCPPending forgets the sessions MarkMCPPending recorded.
func (s Sessions) ClearMCPPending() error {
	return s.Store.ClearMCPPending()
}
