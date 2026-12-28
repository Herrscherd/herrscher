package host

import (
	"context"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/agentlaunch"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/agent/provision"
	"github.com/Herrscherd/herrscher/core/internal/connection"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/state/connectionview"
	"github.com/Herrscherd/herrscher/core/internal/state/sessionstore"
	"github.com/Herrscherd/herrscher/core/keyproxy"
	"github.com/Herrscherd/herrscher/core/modelcatalog"
	"github.com/Herrscherd/herrscher/core/usage"
)

func boundSeedBackend(messages *clitext.Messages, store *state.State, directory *connection.Directory, keys *keyproxy.Proxy, models *modelcatalog.Discovery, limits *usage.LimitsCache, sessions *sessionTable, access *connection.Access, configs provision.SessionConfigs) func(context.Context, state.Session) (contracts.Backend, error) {
	return func(seedCtx context.Context, sess state.Session) (contracts.Backend, error) {
		bound, err := connectionview.Bind(store, directory, sess, time.Now())
		if err != nil {
			return nil, err
		}
		kind, err := agentlaunch.Installed(models).KindIfAny(seedCtx, agentlaunch.WishOf(&bound))
		if err != nil {
			return nil, err
		}
		mcpConfig, err := configs.Write(seedCtx, kind, provision.Scope{Agent: bound.Agent, Parent: bound.Parent, Session: bound.Name})
		if err != nil {
			return nil, err
		}
		return agentlaunch.ForSession(seedCtx, messages, bound, agentlaunch.Means{
			Keys: keys, Models: models, Limits: limits, MCP: mcpConfig, Holder: access,
			Token: sessions.tokens.Lend(seedCtx, sess.Name, sessionstore.Open(store)),
		})
	}
}
