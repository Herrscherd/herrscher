package host

import (
	"context"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/keyproxy"
)

func bindSessionConnection(store *state.State, sess state.Session, now time.Time) (state.Session, error) {
	connID, err := store.BindSessionConnection(sess.Name, sess.Vendor, now)
	if err != nil {
		return sess, err
	}
	sess.Connection = connID
	return sess, nil
}

func boundSeedBackend(messages *hostMessages, store *state.State, keys *keyproxy.Proxy, models *ModelDiscovery, sessions *sessionTable) func(context.Context, state.Session) (contracts.Backend, error) {
	return func(seedCtx context.Context, sess state.Session) (contracts.Backend, error) {
		bound, err := bindSessionConnection(store, sess, time.Now())
		if err != nil {
			return nil, err
		}
		return newSeedBackendWithToken(seedCtx, messages, bound, keys, models, sessions.seedToken(seedCtx, sess.Name, liveSessionAllowed(store)))
	}
}
