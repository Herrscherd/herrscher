package provision

import (
	"context"
	"errors"
	"slices"

	"github.com/Herrscherd/herrscher/core/internal/agent"
)

// Refresh writes again the folder of the session named name from the MCP registry, under the scope the session has now.
func (d *Desk) Refresh(ctx context.Context, name string) error {
	ctx, leave, err := d.enter(ctx)
	if err != nil {
		return err
	}
	defer leave()
	return d.refresh(ctx, name)
}

func (d *Desk) refresh(ctx context.Context, name string) error {
	session, err := d.needs.Sessions.Find(name)
	if err != nil {
		return err
	}
	if session.Folder == "" {
		return nil
	}
	scope := Scope{Agent: session.Agent, Parent: session.Parent, Session: session.Name}
	if session.Agent == "" {
		return d.refreshBare(ctx, session, scope)
	}
	profile, known := d.needs.Agents.Get(session.Agent)
	if !known {
		return &agent.UnknownError{Name: session.Agent}
	}
	launch, err := d.needs.Sessions.Launch(ctx, name)
	if err != nil {
		return err
	}
	profile.Launched = launch.Kind
	profile, _, err = d.serve(ctx, d.needs.Source, profile, session, scope)
	if err != nil {
		return err
	}
	return d.writeAgent(ctx, session, profile)
}

func (d *Desk) refreshBare(ctx context.Context, session Session, scope Scope) error {
	selection, err := d.selectBare(ctx, d.needs.Source, session, scope)
	if err != nil {
		return err
	}
	launch, err := d.needs.Sessions.Launch(ctx, session.Name)
	if err != nil {
		return err
	}
	return d.writeServers(ctx, session, launch, selection)
}

// ChangeMCPUse applies change to the MCP sets, writes again every session whose kept servers it changes, and puts the sets back exactly as they were when one of them cannot be written.
func (d *Desk) ChangeMCPUse(ctx context.Context, change func() error) error {
	ctx, leave, err := d.enter(ctx)
	if err != nil {
		return err
	}
	defer leave()
	sessions := d.needs.Sessions
	restore := sessions.CaptureMCPUse()
	before := d.keptSets()
	if err := sessions.MarkMCPPending(d.foldered()); err != nil {
		return err
	}
	if err := change(); err != nil {
		return errors.Join(err, sessions.ClearMCPPending())
	}
	changed := changedSessions(before, d.keptSets())
	failure := d.refreshAll(ctx, changed)
	if failure == nil {
		return sessions.ClearMCPPending()
	}
	if err := d.rollBack(ctx, restore, changed); err != nil {
		return &RollbackError{Cause: failure, Rollback: err}
	}
	return errors.Join(failure, sessions.ClearMCPPending())
}

func (d *Desk) rollBack(ctx context.Context, restore func() error, changed []string) error {
	rollback, cancel := context.WithTimeout(context.WithoutCancel(ctx), rollbackTimeout)
	defer cancel()
	if err := restore(); err != nil {
		return err
	}
	return d.refreshAll(rollback, changed)
}

func (d *Desk) foldered() []string {
	var names []string
	for _, session := range d.needs.Sessions.All() {
		if session.Folder != "" {
			names = append(names, session.Name)
		}
	}
	slices.Sort(names)
	return names
}

type keptSet struct {
	servers      []string
	always       []string
	selfToolsOff bool
}

func (k keptSet) differs(other keptSet) bool {
	return !slices.Equal(k.servers, other.servers) || !slices.Equal(k.always, other.always) || k.selfToolsOff != other.selfToolsOff
}

func (d *Desk) keptSets() map[string]keptSet {
	kept := make(map[string]keptSet)
	always := d.needs.Sessions.MCPAlwaysLoaded()
	for _, session := range d.needs.Sessions.All() {
		servers := d.needs.Sessions.ActiveMCPNames(session.Agent, session.Parent, session.Name)
		kept[session.Name] = keptSet{
			servers:      slices.Sorted(slices.Values(servers)),
			always:       slices.Sorted(slices.Values(intersection(servers, always))),
			selfToolsOff: d.needs.Sessions.SelfToolsCut(session.Name),
		}
	}
	return kept
}

func intersection(servers, always []string) []string {
	return slices.DeleteFunc(slices.Clone(servers), func(server string) bool { return !slices.Contains(always, server) })
}

func changedSessions(before, after map[string]keptSet) []string {
	var changed []string
	for name, set := range after {
		if set.differs(before[name]) {
			changed = append(changed, name)
		}
	}
	slices.Sort(changed)
	return changed
}

func (d *Desk) refreshAll(ctx context.Context, names []string) error {
	var failures []error
	for _, name := range names {
		if err := d.refresh(ctx, name); err != nil {
			failures = append(failures, &RefreshError{Session: name, Err: err})
		}
	}
	return errors.Join(failures...)
}
