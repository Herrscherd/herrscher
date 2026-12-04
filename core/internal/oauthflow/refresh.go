package oauthflow

import (
	"context"
	"net/http"
	"net/url"
	"sync"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

// Store keeps the tokens of each instance, by its slot, where only the host reads them.
type Store interface {
	Load(ctx context.Context, slot string) (Tokens, error)
	Save(ctx context.Context, slot string, tokens Tokens) error
	Forget(ctx context.Context, slot string) error
}

// Refresher hands out the access token of an instance and refreshes it with
// the provider before it expires. Calls for one slot are serialized, so two
// callers that find the token stale produce one exchange; slots never wait on
// each other.
type Refresher struct {
	endpoint contracts.OAuthEndpoint
	store    Store
	client   *http.Client
	mu       sync.Mutex
	slots    map[string]*sync.Mutex
}

// NewRefresher returns the refresher of the sign in endpoint, keeping its
// tokens in store. A nil client is the default client of the sign in.
func NewRefresher(endpoint contracts.OAuthEndpoint, store Store, client *http.Client) *Refresher {
	return &Refresher{endpoint: endpoint, store: store, client: client, slots: make(map[string]*sync.Mutex)}
}

// Access returns a valid access token for slot, refreshing it first when it is
// stale. A refresh the provider refuses returns ErrReconnect for that slot only.
func (r *Refresher) Access(ctx context.Context, slot string) (string, error) {
	lock := r.lockOf(slot)
	lock.Lock()
	defer lock.Unlock()
	tokens, err := r.store.Load(ctx, slot)
	if err != nil {
		return "", err
	}
	if tokens.Fresh(time.Now()) {
		return tokens.AccessToken, nil
	}
	if tokens.RefreshToken == "" {
		return "", ErrReconnect
	}
	form := url.Values{}
	form.Set("grant_type", "refresh_token")
	form.Set("refresh_token", tokens.RefreshToken)
	refreshed, err := exchange(ctx, clientOf(r.client), r.endpoint, form, ErrReconnect)
	if err != nil {
		return "", err
	}
	if refreshed.RefreshToken == "" {
		refreshed.RefreshToken = tokens.RefreshToken
	}
	if err := r.store.Save(ctx, slot, refreshed); err != nil {
		return "", err
	}
	return refreshed.AccessToken, nil
}

func (r *Refresher) lockOf(slot string) *sync.Mutex {
	r.mu.Lock()
	defer r.mu.Unlock()
	lock, held := r.slots[slot]
	if !held {
		lock = new(sync.Mutex)
		r.slots[slot] = lock
	}
	return lock
}
