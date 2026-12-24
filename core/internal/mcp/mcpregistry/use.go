package mcpregistry

import (
	"context"

	"github.com/Herrscherd/herrscher/core/internal/mcp"
)

// Target is who a change of use is for: an agent, a session, or the default of the agents that choose nothing. The zero Target is the server itself.
type Target struct {
	Agent   string
	Session string
	Default bool
}

func (t Target) single() bool {
	named := 0
	for _, set := range []bool{t.Agent != "", t.Session != "", t.Default} {
		if set {
			named++
		}
	}
	return named <= 1
}

// Enable lets the target use the server.
func (r *Registry) Enable(ctx context.Context, name string, target Target) error {
	return r.setUse(ctx, name, target, true)
}

// Disable keeps the target from using the server.
func (r *Registry) Disable(ctx context.Context, name string, target Target) error {
	return r.setUse(ctx, name, target, false)
}

func (r *Registry) setUse(ctx context.Context, name string, target Target, use bool) error {
	if name == "" {
		return refuse(RefusedNoName, name)
	}
	if !target.single() {
		return refuse(RefusedTargets, name)
	}
	store := r.needs.Store
	switch {
	case target.Agent != "":
		if err := r.needs.Agents.Known(target.Agent); err != nil {
			return err
		}
		return r.changeUse(ctx, name, func() error { return store.SetMCPAgentUse(target.Agent, name, use) })
	case target.Session != "":
		if err := r.needs.Sessions.Known(target.Session); err != nil {
			return err
		}
		return r.changeUse(ctx, name, func() error { return store.SetSessionMCPCut(target.Session, name, !use) })
	case target.Default:
		return r.changeUse(ctx, name, func() error { return store.SetMCPDefaultUse(name, use) })
	}
	_, err := r.update(name, func(server *mcp.Record) { setEnabled(server, use) })
	return err
}

func (r *Registry) changeUse(ctx context.Context, name string, change func() error) error {
	return r.needs.Sessions.ChangeMCPUse(ctx, func() error { return namingUnknown(change(), name) })
}

func setEnabled(server *mcp.Record, enabled bool) {
	if !enabled {
		server.Status, server.Cause, server.Journal = mcp.StatusDisabled, "", ""
		return
	}
	if server.Status == mcp.StatusDisabled {
		server.Status = mcp.StatusPending
	}
}
