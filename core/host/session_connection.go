package host

import (
	"context"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/mcp/mcpregistry"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/keyproxy"
	"github.com/Herrscherd/herrscher/core/modelcatalog"
	"github.com/Herrscherd/herrscher/core/usage"
)

func bindSessionConnection(messages *clitext.Messages, store *state.State, catalog connectionCatalog, sess state.Session, now time.Time) (state.Session, error) {
	entries, err := connectionsOf(messages, catalog, store)
	if err != nil {
		return sess, err
	}
	live := liveConnections(entries)
	connID := sess.Connection
	if connID == "" {
		connID = chooseConnection(store, sess.Person, sess.Vendor, live)
	}
	if connID == "" {
		return sess, nil
	}
	if !live[connID] {
		return sess, connectionStoreError(messages, state.ErrConnectionUnknown, connID)
	}
	if err := store.TouchConnection(connID, sess.Vendor, live, now); err != nil {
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

func boundSeedBackend(messages *clitext.Messages, store *state.State, catalog connectionCatalog, keys *keyproxy.Proxy, models *modelcatalog.Discovery, limits *usage.LimitsCache, sessions *sessionTable, keeper *mcpregistry.Keeper) func(context.Context, state.Session) (contracts.Backend, error) {
	return func(seedCtx context.Context, sess state.Session) (contracts.Backend, error) {
		bound, err := bindSessionConnection(messages, store, catalog, sess, time.Now())
		if err != nil {
			return nil, err
		}
		kind, err := seedKind(seedCtx, models, bound)
		if err != nil {
			return nil, err
		}
		mcpConfig, err := sessionMCPConfigFile(seedCtx, store, keeper, bound, kind)
		if err != nil {
			return nil, err
		}
		return newSeedBackendWithToken(seedCtx, messages, bound, keys, models, limits, sessions.seedToken(seedCtx, sess.Name, liveSessionAllowed(store)), mcpConfig, newShareLedger(store).withSessions(sessions))
	}
}
