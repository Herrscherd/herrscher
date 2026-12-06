package connectors

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"path/filepath"
	"strings"
	"sync"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/internal/filelock"
	"github.com/Herrscherd/herrscher/core/internal/oauthflow"
)

const reserveSuffix = ".reserve"

// ErrSignInNameBusy reports a sign in of a name that another connection holds now, before it has recorded the instance.
var ErrSignInNameBusy = errors.New("another sign in of this name is in progress: try again once it ends")

// OAuthPages are the texts of the page the browser gets after the provider redirects to the host.
type OAuthPages struct {
	Success string
	Failure string
}

// ErrRemoveAgain reports a remove whose tokens were already dropped when the connector failed to forget its own files: running remove again finishes it.
var ErrRemoveAgain = errors.New("the tokens of this instance are already dropped: run remove again to finish")

// ErrClientIDMissing reports a browser sign in or a token refresh of an instance whose client ID setting is empty: the operator fills it in.
var ErrClientIDMissing = errors.New("the client ID of this instance is missing: fill in its client_id setting")

// ErrNotOAuthKind reports a browser sign in asked of a kind that does not run one.
var ErrNotOAuthKind = errors.New("the kind of this instance does not run a browser sign in")

type oauthTokens struct {
	store      oauthflow.Store
	client     *http.Client
	gate       *oauthflow.Gate
	refreshers map[string]*oauthflow.Refresher
	unreadable sync.Map
}

func newOAuthTokens(connector *contracts.Connector, store oauthflow.Store, client *http.Client) *oauthTokens {
	kinds := connector.Kinds()
	refreshers := make(map[string]*oauthflow.Refresher)
	for index := range kinds {
		if kinds[index].SignIn == contracts.SignInOAuth {
			refreshers[kinds[index].Name] = oauthflow.NewRefresher(store, client)
		}
	}
	return &oauthTokens{store: store, client: client, gate: new(oauthflow.Gate), refreshers: refreshers}
}

func (s Service) tokenSlot(instance string) string {
	return "oauth." + s.catalog.family + "." + instance
}

// WithTokenStore is the service keeping the OAuth tokens of its instances in
// store instead of the vault of the daemon.
func (s Service) WithTokenStore(store oauthflow.Store) Service {
	s.oauth = newOAuthTokens(s.connector, store, s.oauth.client)
	return s
}

// WithOAuthClient is the service calling the providers of its OAuth kinds
// with client instead of the default client of the sign in.
func (s Service) WithOAuthClient(client *http.Client) Service {
	s.oauth = newOAuthTokens(s.connector, s.oauth.store, client)
	return s
}

// ConnectOAuth runs the browser sign in of instance's OAuth kind: link receives
// the authorization URL the operator opens, and the tokens are kept in the
// vault before the instance is recorded, so an instance never exists without
// its tokens.
func (s Service) ConnectOAuth(ctx context.Context, instance Instance, link func(string), pages OAuthPages) error {
	return s.ConnectOAuthGuarded(ctx, instance, link, pages, runUnguarded)
}

// ConnectOAuthGuarded is ConnectOAuth whose recording runs inside guard, once the browser sign in is done.
func (s Service) ConnectOAuthGuarded(ctx context.Context, instance Instance, link func(string), pages OAuthPages, guard func(record func() error) error) error {
	if s.kindOf(instance.Kind).SignIn != contracts.SignInOAuth {
		return ErrNotOAuthKind
	}
	endpoint, err := s.endpointOf(instance)
	if err != nil {
		return err
	}
	tokens, err := oauthflow.Authorize(ctx, oauthflow.Request{Endpoint: endpoint, Pages: oauthflow.Pages{Success: pages.Success, Failure: pages.Failure}, Link: link, Client: s.oauth.client, Gate: s.oauth.gate})
	if err != nil {
		return err
	}
	name, err := contracts.ParseConnectorName(instance.Name)
	if err != nil {
		return err
	}
	return guard(func() error { return s.recordOAuth(ctx, instance, name, tokens) })
}

func runUnguarded(record func() error) error {
	return record()
}

func (s Service) recordOAuth(ctx context.Context, instance Instance, name contracts.ConnectorName, tokens oauthflow.Tokens) error {
	release, err := s.reserveName(name)
	if err != nil {
		return err
	}
	defer release()
	if err := s.Free(ctx, name); err != nil {
		return err
	}
	slot := s.tokenSlot(instance.Name)
	if err := s.oauth.store.Save(ctx, slot, tokens); err != nil {
		return err
	}
	if err := s.Add(ctx, instance, nil); err != nil {
		return errors.Join(err, s.forgetSlot(context.WithoutCancel(ctx), instance.Kind, slot))
	}
	return nil
}

func (s Service) endpointOf(instance Instance) (contracts.OAuthEndpoint, error) {
	endpoint := s.kindOf(instance.Kind).OAuth
	if endpoint.ClientIDSetting == "" {
		return endpoint, nil
	}
	clientID := strings.TrimSpace(instance.Settings[endpoint.ClientIDSetting])
	if clientID == "" {
		return contracts.OAuthEndpoint{}, ErrClientIDMissing
	}
	endpoint.ClientID = clientID
	endpoint.ClientIDSetting = ""
	return endpoint, nil
}

func (s Service) reservePath(name contracts.ConnectorName) string {
	return filepath.Join(s.catalog.dir, s.catalog.family+"."+name.String()+reserveSuffix)
}

func (s Service) reserveName(name contracts.ConnectorName) (func(), error) {
	if err := s.catalog.Ensure(); err != nil {
		return nil, err
	}
	release, reserved, err := filelock.TryAcquireAndRemove(s.reservePath(name))
	if err != nil {
		return nil, err
	}
	if !reserved {
		return nil, ErrSignInNameBusy
	}
	return release, nil
}

func (s Service) tokenState(ctx context.Context, instance *Instance) (bool, bool) {
	if s.kindOf(instance.Kind).SignIn != contracts.SignInOAuth {
		return false, false
	}
	tokens, err := s.oauth.store.Load(ctx, s.tokenSlot(instance.Name))
	switch {
	case err == nil:
		s.oauth.unreadable.Delete(instance.Name)
		return tokens.NeedsSignIn, false
	case errors.Is(err, oauthflow.ErrNoTokens):
		return true, false
	}
	if _, warned := s.oauth.unreadable.LoadOrStore(instance.Name, true); !warned {
		slog.Warn("oauth tokens unreadable", "instance", instance.Name, "err", err)
	}
	return false, true
}

func (s Service) forgetTokens(ctx context.Context, instance Instance, record func(oauthflow.Revocation) error) (RevocationOutcome, error) {
	kind := s.kindOf(instance.Kind)
	if kind.SignIn != contracts.SignInOAuth {
		return RevocationNotRequired, nil
	}
	slot := s.tokenSlot(instance.Name)
	refresher, oauth := s.oauth.refreshers[instance.Kind]
	if !oauth || kind.OAuth.RevocationURL == "" {
		return RevocationNotRequired, s.forgetSlot(ctx, instance.Kind, slot)
	}
	endpoint, err := s.endpointOf(instance)
	if err != nil {
		return RevocationNotConfirmed, errors.Join(record(oauthflow.RevocationNotConfirmed), refresher.Forget(ctx, slot))
	}
	return refresher.RevokeAndForget(ctx, slot, endpoint, record)
}

func (s Service) forgetSlot(ctx context.Context, kind, slot string) error {
	if refresher, oauth := s.oauth.refreshers[kind]; oauth {
		return refresher.Forget(ctx, slot)
	}
	return s.oauth.store.Forget(ctx, slot)
}

type oauthSecrets struct {
	inner     contracts.ConnectorSecrets
	refresher *oauthflow.Refresher
	slot      string
	endpoint  contracts.OAuthEndpoint
}

func (s oauthSecrets) Secret(ctx context.Context, key string) (contracts.ConnectorSecret, error) {
	if key != contracts.ConnectorAccessToken {
		return s.inner.Secret(ctx, key)
	}
	access, err := s.refresher.AccessFor(ctx, s.slot, s.endpoint)
	if err != nil {
		return contracts.ConnectorSecret{}, err
	}
	return contracts.NewConnectorSecret(access)
}

func (s oauthSecrets) Replace(ctx context.Context, key string, secret contracts.ConnectorSecret) error {
	if key == contracts.ConnectorAccessToken {
		return contracts.ErrUndeclaredSecret
	}
	return s.inner.Replace(ctx, key, secret)
}
