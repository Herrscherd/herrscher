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
	store       Store
	client      *http.Client
	revokeLimit time.Duration
	mu          sync.Mutex
	slots       map[string]chan struct{}
}

// NewRefresher returns a refresher keeping its tokens in store. A nil client
// is the default client of the sign in.
func NewRefresher(store Store, client *http.Client) *Refresher {
	return &Refresher{store: store, client: client, revokeLimit: revokeTimeout, slots: make(map[string]chan struct{})}
}

// AccessFor returns a valid access token for slot, refreshing it first when it
// is stale, for an instance whose endpoint is endpoint, such as one whose client
// ID the operator gave in a setting of the instance. A refusal that names its
// reason (invalid_grant, invalid_client or unauthorized_client) drops the tokens
// of that slot and returns ErrReconnect. A refusal that names no reason keeps the
// tokens, marks the slot to sign in again and returns ErrNeedsSignIn; a
// marked slot returns ErrNeedsSignIn without asking the provider again. Other
// failures keep the tokens. The other slots are untouched.
func (r *Refresher) AccessFor(ctx context.Context, slot string, endpoint contracts.OAuthEndpoint) (string, error) {
	return r.Renew(ctx, slot, endpoint, "", false)
}

// Renew is AccessFor with the resource the tokens are bound to, sent with the
// refresh (RFC 8707) when set, and force, which refreshes even a fresh token,
// for a call the server refused with 401.
func (r *Refresher) Renew(ctx context.Context, slot string, endpoint contracts.OAuthEndpoint, resource string, force bool) (string, error) {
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
	if !force && tokens.Fresh(time.Now()) {
		return tokens.AccessToken, nil
	}
	if tokens.RefreshToken == "" {
		return "", r.reconnect(ctx, slot)
	}
	form := url.Values{}
	form.Set("grant_type", "refresh_token")
	form.Set("refresh_token", tokens.RefreshToken)
	if resource != "" {
		form.Set("resource", resource)
	}
	refreshed, err := exchange(ctx, clientOf(r.client), endpoint, form, ErrReconnect, ErrUnnamedRefusal)
	if errors.Is(err, ErrReconnect) {
		return "", r.reconnect(ctx, slot)
	}
	if errors.Is(err, ErrUnnamedRefusal) {
		return "", r.markNeedsSignIn(ctx, slot, tokens)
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

// Replace writes the tokens of slot in place of the stored ones. It waits for a
// refresh of that slot in flight to end, so that the refresh never writes the
// previous tokens back over them.
func (r *Refresher) Replace(ctx context.Context, slot string, tokens Tokens) error {
	release, err := r.lockSlot(ctx, slot)
	if err != nil {
		return err
	}
	defer release()
	return r.store.Save(ctx, slot, tokens)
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

// RevokeAndForget revokes the tokens of slot at the provider of endpoint, then drops them.
func (r *Refresher) RevokeAndForget(ctx context.Context, slot string, endpoint contracts.OAuthEndpoint, onRevoked func(Revocation) error) (Revocation, error) {
	release, err := r.lockSlot(ctx, slot)
	if err != nil {
		return RevocationNotConfirmed, err
	}
	defer release()
	outcome := RevocationConfirmed
	if r.revokeStored(ctx, slot, endpoint) != nil {
		outcome = RevocationNotConfirmed
	}
	recordErr := onRevoked(outcome)
	return outcome, errors.Join(recordErr, r.store.Forget(ctx, slot))
}

func (r *Refresher) revokeStored(ctx context.Context, slot string, endpoint contracts.OAuthEndpoint) error {
	tokens, err := r.store.Load(ctx, slot)
	if errors.Is(err, ErrNoTokens) {
		return nil
	}
	if err != nil {
		return ErrRevocationNotConfirmed
	}
	return revoke(ctx, r.client, endpoint, tokens, r.revokeLimit)
}

func (r *Refresher) markNeedsSignIn(ctx context.Context, slot string, tokens Tokens) error {
	tokens.NeedsSignIn = true
	if err := r.store.Save(context.WithoutCancel(ctx), slot, tokens); err != nil {
		return errors.Join(ErrUnnamedRefusal, ErrNeedsSignIn, err)
	}
	return errors.Join(ErrUnnamedRefusal, ErrNeedsSignIn)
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
