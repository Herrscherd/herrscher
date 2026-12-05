package manager

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/mcpregistry"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/vault"
)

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

// RefreshMCP writes again the provider files of the session named name from the MCP registry, under the scope the session has now.
func (h *Handler) RefreshMCP(ctx context.Context, name string) error {
	h.mcpMu.Lock()
	defer h.mcpMu.Unlock()
	ctx, cancel := h.mcpOperationContext(ctx)
	defer cancel()
	return h.refreshMCPLocked(ctx, name)
}

func (h *Handler) refreshMCPLocked(ctx context.Context, name string) error {
	sess, found := h.st.FindSession(name)
	if !found {
		return &SessionNotFoundError{Name: name}
	}
	if sess.Worktree == "" {
		return nil
	}
	scope := mcpregistry.Scope{Agent: sess.Agent, Parent: sess.Parent, Session: sess.Name}
	role := agent.DelegationRole(sess.Parent)
	if sess.Agent == "" {
		return h.refreshWithoutAgent(ctx, sess, scope, role)
	}
	spec, found := h.agents.Get(sess.Agent)
	if !found {
		return &UnknownAgentError{Name: sess.Agent}
	}
	spec.Role = role
	spec.MCPSource = mcpregistry.Source(ctx, h.st, vault.DefaultDir(), scope)
	return h.materializeOn(ctx, sess.Host, spec, sess.Worktree, sess.Approvals != approval.ModeBypass.String())
}

func (h *Handler) refreshWithoutAgent(ctx context.Context, sess state.Session, scope mcpregistry.Scope, role string) error {
	selection, err := agent.Agent{MCPSource: mcpregistry.Source(ctx, h.st, vault.DefaultDir(), scope)}.SelectMCP(role)
	if err != nil {
		return err
	}
	return h.materializeMCPOn(ctx, sess.Host, sess.Worktree, selection)
}

func (h *Handler) materializeMCPOn(ctx context.Context, hostName, worktreePath string, selection agent.MCPSelection) error {
	if hostName == "" || h.hs == nil {
		return agent.ProvisionMCP(ctx, worktreePath, selection)
	}
	return h.hs.MaterializeMCP(ctx, hostName, selection, worktreePath)
}

// ChangeMCPUse applies change to the MCP sets, regenerates every session whose kept servers it changes, and puts the sets back exactly as they were when a regeneration fails.
func (h *Handler) ChangeMCPUse(ctx context.Context, change func() error) error {
	h.mcpMu.Lock()
	defer h.mcpMu.Unlock()
	ctx, cancel := h.mcpOperationContext(ctx)
	defer cancel()
	previous := h.st.CaptureMCPUse()
	before := h.keptMCP()
	if err := change(); err != nil {
		return err
	}
	changed := changedMCPSessions(before, h.keptMCP())
	err := h.refreshAll(ctx, changed)
	if err == nil {
		return nil
	}
	rollback, cancelRollback := mcpRollbackContext(ctx)
	defer cancelRollback()
	if restoreErr := h.st.RestoreMCPUse(previous); restoreErr != nil {
		return errors.Join(err, restoreErr)
	}
	return errors.Join(err, h.refreshAll(rollback, changed))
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
