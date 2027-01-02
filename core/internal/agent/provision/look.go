package provision

import (
	"context"
	"log/slog"

	"github.com/Herrscherd/herrscher/core/internal/agent"
)

// LookFiles reads the provider files of the sessions on this machine without writing any of them and without taking the slot of the desk. Each session is looked at in the file relOf names for its backend kind, against the content a refresh would write; a session whose backend has no such file is left out.
func (d *Desk) LookFiles(ctx context.Context, relOf func(kind string) (string, bool)) []agent.SessionFile {
	var looks []agent.SessionFile
	for _, session := range d.needs.Sessions.All() {
		if session.Host != "" || session.Folder == "" {
			continue
		}
		launch, err := d.needs.Sessions.Launch(ctx, session.Name)
		if err != nil {
			slog.Warn("read the backend of a session", "session", session.Name, "err", err)
			continue
		}
		rel, declared := relOf(launch.Kind)
		if !declared {
			continue
		}
		looks = append(looks, d.lookFile(ctx, session, launch, rel))
	}
	return looks
}

func (d *Desk) lookFile(ctx context.Context, session Session, launch Launch, rel string) agent.SessionFile {
	expected, err := d.expectedFiles(ctx, session, launch)
	if err != nil {
		return agent.SessionFile{Kind: launch.Kind, Look: agent.FileLook{Rel: rel, State: agent.FileFailed}}
	}
	return agent.SessionFile{Kind: launch.Kind, Look: agent.LookAtFile(ctx, session.Folder, rel, expected[rel], &d.questions)}
}

func (d *Desk) expectedFiles(ctx context.Context, session Session, launch Launch) (map[string][]byte, error) {
	scope := Scope{Agent: session.Agent, Parent: session.Parent, Session: session.Name}
	if session.Agent == "" {
		selection, err := d.selectBare(ctx, session, scope)
		if err != nil {
			return nil, err
		}
		return d.needs.Workspaces.StageMCP(ctx, agent.SessionWorkspace{Worktree: session.Folder, Kind: launch.Kind, Selection: selection, Approvals: launch.Gated})
	}
	profile, known := d.needs.Agents.Get(session.Agent)
	if !known {
		return nil, &agent.UnknownError{Name: session.Agent}
	}
	profile.Launched = launch.Kind
	profile, _, err := d.serve(ctx, profile, session, scope)
	if err != nil {
		return nil, err
	}
	return d.needs.Workspaces.Stage(ctx, profile, session.Folder, agent.SelfBin())
}
