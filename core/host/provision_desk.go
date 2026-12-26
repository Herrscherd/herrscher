package host

import (
	"context"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/agent/provision"
	"github.com/Herrscherd/herrscher/core/internal/manager"
)

type sessionFolders struct {
	desk *provision.Desk
}

func (f sessionFolders) Provision(ctx context.Context, asked manager.Provisioning) (manager.Provisioned, error) {
	outcome, err := f.desk.Provision(ctx, provision.Request{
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
			launched, err := asked.Launch(ctx, profile)
			return provision.Launch(launched), err
		},
	})
	return manager.Provisioned(outcome), err
}

func (f sessionFolders) Refresh(ctx context.Context, name string) error {
	return f.desk.Refresh(ctx, name)
}

func (sessionFolders) WriteLimit() time.Duration {
	return provision.OperationTimeout
}
