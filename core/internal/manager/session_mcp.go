package manager

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/Herrscherd/herrscher/core/internal/session/launch"
	"github.com/Herrscherd/herrscher/core/internal/session/roster"

	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

// MCPScope names the session whose MCP servers are asked for: its agent, the parent whose set it inherits when the agent has none, and its own name for its cut.
type MCPScope struct {
	Agent   string
	Parent  string
	Session string
}

// MCPSourceOf gives the MCP servers of the session a scope names.
type MCPSourceOf func(ctx context.Context, scope MCPScope) agent.MCPSource

// MCPRefreshError reports a session whose provider files could not be written again after a change of the MCP sets.
type MCPRefreshError struct {
	Session string
	Err     error
}

func (e *MCPRefreshError) Error() string {
	return fmt.Sprintf("refresh the MCP servers of %q: %v", e.Session, e.Err)
}

func (e *MCPRefreshError) Unwrap() error {
	return e.Err
}

// MCPRollbackError reports a failed change whose previous MCP set could not be put back.
type MCPRollbackError struct {
	Cause    error
	Rollback error
}

func (e *MCPRollbackError) Error() string {
	return fmt.Sprintf("the previous MCP set could not be put back: %v; putting it back failed too: %v", e.Cause, e.Rollback)
}

func (e *MCPRollbackError) Unwrap() []error {
	return []error{e.Cause, e.Rollback}
}

// RefreshMCP writes again the provider files of the session named name from the MCP registry, under the scope the session has now.
func (h *Handler) RefreshMCP(ctx context.Context, name string) error {
	ctx, leave, enterErr := h.enterMCP(ctx)
	if enterErr != nil {
		return enterErr
	}
	defer leave()
	return h.refreshMCPLocked(ctx, name)
}

func (h *Handler) refreshMCPLocked(ctx context.Context, name string) error {
	sess, found := h.st.FindSession(name)
	if !found {
		return &roster.NotFoundError{Name: name}
	}
	if sess.Worktree == "" {
		return nil
	}
	scope := MCPScope{Agent: sess.Agent, Parent: sess.Parent, Session: sess.Name}
	role := agent.DelegationRole(sess.Parent)
	if sess.Agent == "" {
		return h.refreshWithoutAgent(ctx, sess, scope, role)
	}
	spec, found := h.agents.Get(sess.Agent)
	if !found {
		return &UnknownAgentError{Name: sess.Agent}
	}
	kind, err := h.launch.Vendor(ctx, sessionRuntime(sess))
	if err != nil {
		return err
	}
	spec.Launched = kind
	spec.Role = role
	spec.MCPSource = h.mcpSource(ctx, scope).Once()
	selection, err := spec.SelectMCP(role)
	if err != nil {
		return err
	}
	spec.MCPNotice = h.mcpDropNotice(h.noticeLanguage(sess.Language), selection)
	return h.materializeOn(h.withTrackedConsent(ctx, sess.Name), sess.Host, spec, sess.Worktree)
}

func (h *Handler) refreshWithoutAgent(ctx context.Context, sess state.Session, scope MCPScope, role string) error {
	selection, err := agent.Agent{MCPSource: h.mcpSource(ctx, scope)}.SelectMCP(role)
	if err != nil {
		return err
	}
	kind, err := h.launch.Vendor(ctx, sessionRuntime(sess))
	if err != nil {
		return err
	}
	return h.materializeMCPOn(h.withTrackedConsent(ctx, sess.Name), sess.Host, agent.SessionWorkspace{
		Worktree: sess.Worktree, Kind: kind, Selection: selection, Approvals: h.gatesApprovals(sess.Approvals, sess.Vendor),
	})
}

func sessionRuntime(sess state.Session) launch.Runtime {
	return launch.Runtime{Cmd: sess.Cmd, Backend: sess.Backend, Agent: sess.Agent, Vendor: sess.Vendor, Model: sess.ModelID}
}

func (h *Handler) materializeMCPOn(ctx context.Context, hostName string, session agent.SessionWorkspace) error {
	if hostName == "" || h.hs == nil {
		return h.workspaces.ProvisionMCP(ctx, session)
	}
	return h.hs.MaterializeMCP(ctx, hostName, session.Kind, session.Selection, session.Worktree)
}

// ChangeMCPUse applies change to the MCP sets, regenerates every session whose kept servers it changes, and puts the sets back exactly as they were when a regeneration fails.
func (h *Handler) ChangeMCPUse(ctx context.Context, change func() error) error {
	ctx, leave, enterErr := h.enterMCP(ctx)
	if enterErr != nil {
		return enterErr
	}
	defer leave()
	previous := h.st.CaptureMCPUse()
	before := h.keptMCP()
	if err := h.st.MarkMCPPending(h.sessionsWithWorktree()); err != nil {
		return err
	}
	if err := change(); err != nil {
		return errors.Join(err, h.st.ClearMCPPending())
	}
	changed := changedMCPSessions(before, h.keptMCP())
	err := h.refreshAll(ctx, changed)
	if err == nil {
		return h.st.ClearMCPPending()
	}
	rollback, cancelRollback := mcpRollbackContext(ctx)
	defer cancelRollback()
	if restoreErr := h.st.RestoreMCPUse(previous); restoreErr != nil {
		return &MCPRollbackError{Cause: err, Rollback: restoreErr}
	}
	if rollbackErr := h.refreshAll(rollback, changed); rollbackErr != nil {
		return &MCPRollbackError{Cause: err, Rollback: rollbackErr}
	}
	return errors.Join(err, h.st.ClearMCPPending())
}

func (h *Handler) sessionsWithWorktree() []string {
	var names []string
	sessions := h.st.SnapshotSessions()
	for index := range sessions {
		if sessions[index].Worktree != "" {
			names = append(names, sessions[index].Name)
		}
	}
	slices.Sort(names)
	return names
}

func (h *Handler) keptMCP() map[string][]string {
	kept := make(map[string][]string)
	sessions := h.st.SnapshotSessions()
	for idx := range sessions {
		names := h.st.ActiveMCPNames(sessions[idx].Agent, sessions[idx].Parent, sessions[idx].Name)
		slices.Sort(names)
		kept[sessions[idx].Name] = names
	}
	return kept
}

func changedMCPSessions(before, after map[string][]string) []string {
	var changed []string
	for name, names := range after {
		if !slices.Equal(before[name], names) {
			changed = append(changed, name)
		}
	}
	slices.Sort(changed)
	return changed
}

func (h *Handler) refreshAll(ctx context.Context, sessions []string) error {
	var errs []error
	for _, name := range sessions {
		if err := h.refreshMCPLocked(ctx, name); err != nil {
			errs = append(errs, &MCPRefreshError{Session: name, Err: err})
		}
	}
	return errors.Join(errs...)
}
