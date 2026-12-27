package host

import (
	"context"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/connection"
	"github.com/Herrscherd/herrscher/core/internal/mcp/mcpregistry"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/keyproxy"
	"github.com/Herrscherd/herrscher/core/modelcatalog"
	"github.com/Herrscherd/herrscher/core/usage"
)

func bindSessionConnection(store *state.State, directory *connection.Directory, sess state.Session, now time.Time) (state.Session, error) {
	connID, err := directory.Bind(connection.Use{Person: sess.Person, Vendor: sess.Vendor, Connection: sess.Connection}, now)
	if err != nil {
		return sess, err
	}
	if connID != sess.Connection {
		if err := store.SetSessionConnection(sess.Name, connID); err != nil {
			return sess, err
		}
	}
	sess.Connection = connID
	return sess, nil
}

func boundSeedBackend(messages *clitext.Messages, store *state.State, directory *connection.Directory, keys *keyproxy.Proxy, models *modelcatalog.Discovery, limits *usage.LimitsCache, sessions *sessionTable, access *connection.Access, keeper *mcpregistry.Keeper) func(context.Context, state.Session) (contracts.Backend, error) {
	return func(seedCtx context.Context, sess state.Session) (contracts.Backend, error) {
		bound, err := bindSessionConnection(store, directory, sess, time.Now())
		if err != nil {
			return nil, err
		}
		kind, err := installedBackends(models).KindIfAny(seedCtx, wishOf(&bound))
		if err != nil {
			return nil, err
		}
		mcpConfig, err := sessionMCPConfigFile(seedCtx, store, keeper, bound, kind)
		if err != nil {
			return nil, err
		}
		return newSeedBackendWithToken(seedCtx, messages, bound, keys, models, limits, sessions.tokens.Lend(seedCtx, sess.Name, liveSessionAllowed(store)), mcpConfig, access)
	}
}

func sessionKeepsAccess(store *state.State, name string) func() bool {
	if store == nil {
		return nil
	}
	return func() bool {
		sess, ok := store.FindSession(name)
		return !ok || sess.Connection == "" || store.RightOn(sess.Connection, sess.Person).Kept
	}
}

func liveSessionAllowed(store *state.State) func(session string) bool {
	return func(session string) bool {
		sess, ok := store.FindSession(session)
		return ok && !sess.Archived
	}
}
