package oauthflow

import (
	"context"
	"errors"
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
	slots    map[string]chan struct{}
}

// NewRefresher returns the refresher of the sign in endpoint, keeping its
// tokens in store. A nil client is the default client of the sign in.
func NewRefresher(endpoint contracts.OAuthEndpoint, store Store, client *http.Client) *Refresher {
	return &Refresher{endpoint: endpoint, store: store, client: client, slots: make(map[string]chan struct{})}
}

// Access returns a valid access token for slot, refreshing it first when it is
// stale. A refusal that names its reason (invalid_grant, invalid_client or
// unauthorized_client) drops the tokens of that slot and returns ErrReconnect.
// A refusal that names no reason keeps the tokens, marks the slot to sign in
// again and returns ErrUnnamedRefusal once; a marked slot returns
// ErrNeedsSignIn without asking the provider again. Other failures keep the
// tokens. The other slots are untouched.
func (r *Refresher) Access(ctx context.Context, slot string) (string, error) {
	return r.AccessFor(ctx, slot, r.endpoint)
}

// AccessFor is Access for an instance whose endpoint is endpoint, such as one
// whose client ID the operator gave in a setting of the instance.
func (r *Refresher) AccessFor(ctx context.Context, slot string, endpoint contracts.OAuthEndpoint) (string, error) {
	release, err := r.lockSlot(ctx, slot)
	if err != nil {
		return "", err
	}
	defer release()
	tokens, err := r.store.Load(ctx, slot)
	if err != nil {
		return "", err
	}
	if tokens.NeedsSignIn {
		return "", ErrNeedsSignIn
	}
	if tokens.Fresh(time.Now()) {
		return tokens.AccessToken, nil
	}
	if tokens.RefreshToken == "" {
		return "", r.reconnect(ctx, slot)
	}
	form := url.Values{}
	form.Set("grant_type", "refresh_token")
	form.Set("refresh_token", tokens.RefreshToken)
	refreshed, err := exchange(ctx, clientOf(r.client), endpoint, form, ErrReconnect, ErrUnnamedRefusal)
	if errors.Is(err, ErrReconnect) {
		return "", r.reconnect(ctx, slot)
	}
	if errors.Is(err, ErrUnnamedRefusal) {
		return "", r.markNeedsSignIn(ctx, slot, tokens, err)
	}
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

// Forget drops the tokens of slot. It waits for a refresh of that slot in
// flight to end, so that the refresh never writes the slot back after it was
// dropped.
func (r *Refresher) Forget(ctx context.Context, slot string) error {
	release, err := r.lockSlot(ctx, slot)
	if err != nil {
		return err
	}
	defer release()
	return r.store.Forget(ctx, slot)
}

func (r *Refresher) markNeedsSignIn(ctx context.Context, slot string, tokens Tokens, cause error) error {
	tokens.NeedsSignIn = true
	if err := r.store.Save(context.WithoutCancel(ctx), slot, tokens); err != nil {
		return errors.Join(cause, err)
	}
	return cause
}

func (r *Refresher) reconnect(ctx context.Context, slot string) error {
	if err := r.store.Forget(context.WithoutCancel(ctx), slot); err != nil {
		return errors.Join(ErrReconnect, err)
	}
	return ErrReconnect
}

func (r *Refresher) lockSlot(ctx context.Context, slot string) (func(), error) {
	if err := ctx.Err(); err != nil {
		return nil, errors.Join(ErrTokensBusy, err)
	}
	lock := r.slotOf(slot)
	select {
	case lock <- struct{}{}:
		return func() { <-lock }, nil
	case <-ctx.Done():
		return nil, errors.Join(ErrTokensBusy, ctx.Err())
	}
}

func (r *Refresher) slotOf(slot string) chan struct{} {
	r.mu.Lock()
	defer r.mu.Unlock()
	lock, held := r.slots[slot]
	if !held {
		lock = make(chan struct{}, 1)
		r.slots[slot] = lock
	}
	return lock
}
