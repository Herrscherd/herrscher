package oauthflow

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

const (
	goodCode     = "good-code"
	goodRefresh  = "refresh-1"
	clientID     = "client-test"
	clientSecret = "public-secret"
)

type fakeProvider struct {
	t         *testing.T
	server    *httptest.Server
	mu        sync.Mutex
	challenge string
	forged    string
	exchanges int
	refreshes int
	refuse    bool
	failing   bool
	status    int
	body      string
	gate      chan struct{}
	entered   chan struct{}
	wg        sync.WaitGroup
}

func newFakeProvider(t *testing.T) *fakeProvider {
	t.Helper()
	provider := &fakeProvider{t: t}
	provider.server = httptest.NewServer(http.HandlerFunc(provider.serve))
	t.Cleanup(func() {
		provider.server.Close()
		provider.wg.Wait()
	})
	return provider
}

func (p *fakeProvider) endpoint() contracts.OAuthEndpoint {
	return contracts.OAuthEndpoint{
		AuthURL:            p.server.URL + "/authorize",
		TokenURL:           p.server.URL + "/token",
		ClientID:           clientID,
		PublicClientSecret: clientSecret,
		Scopes:             []string{"scope.one", "scope.two"},
	}
}

func (p *fakeProvider) serve(writer http.ResponseWriter, request *http.Request) {
	if err := request.ParseForm(); err != nil {
		http.Error(writer, err.Error(), http.StatusBadRequest)
		return
	}
	switch request.URL.Path {
	case "/token":
		p.token(writer, request)
	default:
		http.NotFound(writer, request)
	}
}

func (p *fakeProvider) token(writer http.ResponseWriter, request *http.Request) {
	if p.gate != nil && request.PostForm.Get("grant_type") == "refresh_token" {
		p.entered <- struct{}{}
		<-p.gate
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if request.PostForm.Get("client_id") != clientID || request.PostForm.Get("client_secret") != clientSecret {
		p.writeStatus(writer, http.StatusUnauthorized, "invalid_client")
		return
	}
	if p.failing {
		if request.PostForm.Get("grant_type") == "refresh_token" {
			p.refreshes++
		}
		p.writeRaw(writer, p.status, p.body)
		return
	}
	switch request.PostForm.Get("grant_type") {
	case "authorization_code":
		p.exchanges++
		if request.PostForm.Get("code") != goodCode || !p.verified(request.PostForm.Get("code_verifier")) {
			p.writeStatus(writer, http.StatusBadRequest, "invalid_grant")
			return
		}
		p.writeTokens(writer, fmt.Sprintf("AT-%d", p.exchanges), goodRefresh)
	case "refresh_token":
		p.refreshes++
		if p.refuse || request.PostForm.Get("refresh_token") != goodRefresh {
			p.writeStatus(writer, http.StatusBadRequest, "invalid_grant")
			return
		}
		p.writeTokens(writer, fmt.Sprintf("AT-refreshed-%d", p.refreshes), "")
	default:
		p.writeStatus(writer, http.StatusBadRequest, "unsupported_grant_type")
	}
}

func (p *fakeProvider) verified(verifier string) bool {
	sum := sha256.Sum256([]byte(verifier))
	return verifier != "" && base64.RawURLEncoding.EncodeToString(sum[:]) == p.challenge
}

func (p *fakeProvider) browser(link string, query url.Values) {
	p.wg.Add(1)
	go func() {
		defer p.wg.Done()
		authURL, err := url.Parse(link)
		if err != nil {
			p.t.Errorf("authorization URL: %v", err)
			return
		}
		p.recordChallenge(authURL)
		redirect := authURL.Query().Get("redirect_uri")
		if !strings.HasPrefix(redirect, "http://127.0.0.1:") {
			p.t.Errorf("redirect %q is not on the loopback", redirect)
		}
		if query.Get("state") == "" {
			query.Set("state", authURL.Query().Get("state"))
		}
		p.visit(redirect + "?" + query.Encode())
	}()
}

func (p *fakeProvider) answerAt(link, redirect string, query url.Values) {
	authURL, err := url.Parse(link)
	if err != nil {
		p.t.Errorf("authorization URL: %v", err)
		return
	}
	p.recordChallenge(authURL)
	p.visit(redirect + "?" + query.Encode())
}

func (p *fakeProvider) recordChallenge(authURL *url.URL) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.challenge = authURL.Query().Get("code_challenge")
	if p.forged != "" {
		p.challenge = p.forged
	}
}

func (p *fakeProvider) visit(target string) {
	request, err := http.NewRequestWithContext(context.Background(), http.MethodGet, target, http.NoBody)
	if err != nil {
		p.t.Errorf("the redirect request could not be built: %v", err)
		return
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		return
	}
	if _, err := io.Copy(io.Discard, response.Body); err != nil {
		p.t.Errorf("the redirect answer could not be read: %v", err)
	}
	if err := response.Body.Close(); err != nil {
		p.t.Errorf("the redirect answer could not be closed: %v", err)
	}
}

func (p *fakeProvider) counts() (int, int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.exchanges, p.refreshes
}

func (p *fakeProvider) writeTokens(writer http.ResponseWriter, access, refresh string) {
	writer.Header().Set("Content-Type", "application/json")
	body := fmt.Sprintf(`{"access_token":%q,"expires_in":3600`, access)
	if refresh != "" {
		body += fmt.Sprintf(`,"refresh_token":%q`, refresh)
	}
	p.reply(writer, body+"}")
}

func (p *fakeProvider) writeRaw(writer http.ResponseWriter, status int, body string) {
	writer.Header().Set("Content-Type", "application/json")
	writer.WriteHeader(status)
	p.reply(writer, body)
}

func (p *fakeProvider) writeStatus(writer http.ResponseWriter, status int, code string) {
	writer.Header().Set("Content-Type", "application/json")
	writer.WriteHeader(status)
	p.reply(writer, fmt.Sprintf(`{"error":%q}`, code))
}

func (p *fakeProvider) reply(writer http.ResponseWriter, body string) {
	if _, err := io.WriteString(writer, body); err != nil {
		p.t.Errorf("the provider could not answer: %v", err)
	}
}

type memoryStore struct {
	mu    sync.Mutex
	slots map[string]Tokens
	saves int
}

func newMemoryStore() *memoryStore {
	return &memoryStore{slots: make(map[string]Tokens)}
}

func (s *memoryStore) Load(_ context.Context, slot string) (Tokens, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	tokens, held := s.slots[slot]
	if !held {
		return Tokens{}, ErrNoTokens
	}
	return tokens, nil
}

func (s *memoryStore) Save(_ context.Context, slot string, tokens Tokens) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.saves++
	s.slots[slot] = tokens
	return nil
}

func (s *memoryStore) Forget(_ context.Context, slot string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.slots, slot)
	return nil
}
