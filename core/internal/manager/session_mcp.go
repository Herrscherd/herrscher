package manager

import (
	"context"
	"errors"
	"fmt"

	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/mcpregistry"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/vault"
)

var errNoSuchSession = errors.New("no such session")

// RefreshMCP writes again the provider files of the session named name from the MCP registry, under the scope the session has now:
// after a change of its cut or of its agent's set, the next generation is this one. A session without a worktree has nothing to write.
func (h *Handler) RefreshMCP(ctx context.Context, name string) error {
	sess, found := h.st.FindSession(name)
	if !found {
		return fmt.Errorf("refresh the MCP servers: %w: %q", errNoSuchSession, name)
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
	if sess.Host != "" {
		h.log.Warn("mcp servers not written for a session without agent on a remote host", "session", sess.Name, "host", sess.Host)
		return nil
	}
	selection, err := agent.Agent{MCPSource: mcpregistry.Source(ctx, h.st, vault.DefaultDir(), scope)}.SelectMCP(role)
	if err != nil {
		return err
	}
	return agent.ProvisionMCP(ctx, sess.Worktree, selection)
}
