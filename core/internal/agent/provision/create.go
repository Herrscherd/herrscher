package provision

import (
	"context"

	"github.com/Herrscherd/herrscher/core/internal/agent"
)

// Request is a session being created, whose folder is ready but holds nothing of its backend yet. Launch says what the session starts once the profile of its agent is known: the zero profile when it has none. AsksApprovals is a session that wants its approvals hooked even when no MCP server is written.
type Request struct {
	Session       Session
	AsksApprovals bool
	Launch        func(ctx context.Context, profile agent.Agent) (Launch, error)
}

// Outcome is what a new session was given. HookErr is why its approvals hook could not be written, when the session starts all the same.
type Outcome struct {
	Selection       agent.MCPSelection
	HookErr         error
	SoulFingerprint string
}

// Provision writes the folder of a session being created. A session without a folder of its own is given nothing.
func (d *Desk) Provision(ctx context.Context, request Request) (Outcome, error) {
	if request.Session.Folder == "" {
		return Outcome{}, nil
	}
	ctx, leave, err := d.enter(ctx)
	if err != nil {
		return Outcome{}, err
	}
	defer leave()
	if request.Session.Agent == "" {
		return d.provisionBare(ctx, request)
	}
	return d.provisionAgent(ctx, request)
}

func (d *Desk) provisionAgent(ctx context.Context, request Request) (Outcome, error) {
	session := request.Session
	profile, known := d.needs.Agents.Get(session.Agent)
	if !known {
		return Outcome{}, &agent.UnknownError{Name: session.Agent}
	}
	launch, err := request.Launch(ctx, profile)
	if err != nil {
		return Outcome{}, agentRefusal(session.Agent, err)
	}
	profile.Launched = launch.Kind
	profile, selection, err := d.serve(ctx, d.needs.Source, profile, session, Scope{Agent: session.Agent, Parent: session.Parent})
	if err != nil {
		return Outcome{}, agentRefusal(session.Agent, err)
	}
	d.logSelection(session.Name, selection)
	fingerprint, err := profile.SoulFingerprint()
	if err != nil {
		return Outcome{}, agentRefusal(session.Agent, err)
	}
	if err := d.writeAgent(ctx, session, profile); err != nil {
		return Outcome{}, agentRefusal(session.Agent, err)
	}
	return Outcome{Selection: selection, SoulFingerprint: fingerprint}, nil
}

func (d *Desk) serve(ctx context.Context, source SourceOf, profile agent.Agent, session Session, scope Scope) (agent.Agent, agent.MCPSelection, error) {
	profile.Role = agent.DelegationRole(session.Parent)
	profile.MCPSource = source(ctx, scope).Once()
	profile.SelfToolsOff = d.needs.Sessions.SelfToolsCut(session.Name)
	selection, err := profile.SelectMCP(profile.Role)
	if err != nil {
		return agent.Agent{}, agent.MCPSelection{}, err
	}
	profile.MCPNotice = d.dropNotice(session.Language, selection)
	return profile, selection, nil
}

func (d *Desk) provisionBare(ctx context.Context, request Request) (Outcome, error) {
	session := request.Session
	selection, err := d.selectBare(ctx, d.needs.Source, session, Scope{Parent: session.Parent})
	if err != nil {
		return Outcome{}, sessionRefusal(session.Name, err)
	}
	bare := len(selection.Servers) == 0
	if bare && !request.AsksApprovals {
		return Outcome{Selection: selection}, nil
	}
	d.logSelection(session.Name, selection)
	launch, err := request.Launch(ctx, agent.Agent{})
	if err != nil {
		return Outcome{}, sessionRefusal(session.Name, err)
	}
	err = d.writeServers(ctx, session, launch, selection)
	if bare {
		return Outcome{Selection: selection, HookErr: d.hookFailure(session.Name, err)}, nil
	}
	if err != nil {
		return Outcome{}, sessionRefusal(session.Name, err)
	}
	return Outcome{Selection: selection}, nil
}

func (d *Desk) selectBare(ctx context.Context, source SourceOf, session Session, scope Scope) (agent.MCPSelection, error) {
	return agent.Agent{MCPSource: source(ctx, scope), SelfToolsOff: d.needs.Sessions.SelfToolsCut(session.Name)}.SelectMCP(agent.DelegationRole(session.Parent))
}

func (d *Desk) hookFailure(session string, err error) error {
	if err == nil {
		return nil
	}
	d.needs.Log.Warn("workspace not fully prepared", "session", session, "err", err)
	if agent.IsFileRefusal(err) {
		return nil
	}
	return err
}

func (d *Desk) logSelection(session string, selection agent.MCPSelection) {
	if !selection.Applied {
		return
	}
	d.needs.Log.Info("mcp profile applied", "session", session, "role", selection.Role, "kept", selection.Kept, "dropped", selection.Dropped)
}
