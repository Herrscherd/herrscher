package oauthflow

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

const (
	callbackPath = "/callback"
	loopbackIP   = "127.0.0.1"
	loopbackName = "localhost"
)

// Gate lets one sign in at a time through: a sign in that finds another one
// waiting for the operator is refused with ErrFlowBusy.
type Gate struct {
	mu sync.Mutex
}

// Enter takes the gate for one sign in and returns the function that gives it
// back, or ErrFlowBusy when another sign in holds it.
func (g *Gate) Enter() (func(), error) {
	if !g.mu.TryLock() {
		return nil, ErrFlowBusy
	}
	return g.mu.Unlock, nil
}

// Request is one sign in of a SignInOAuth kind. Link receives the authorization
// URL the operator opens; it is the only place the link goes. Wait bounds the
// sign in and is DefaultWait when zero. Client carries the calls to the
// provider and is the default client when nil. Gate, when set, admits one sign
// in at a time.
type Request struct {
	Endpoint contracts.OAuthEndpoint
	Pages    Pages
	Link     func(link string)
	Wait     time.Duration
	Client   *http.Client
	Gate     *Gate
	Resource string
}

type answer struct {
	code      string
	err       error
	delivered chan struct{}
}

// Authorize runs the sign in: it listens on a loopback port the system picks,
// hands the authorization URL to req.Link, waits for the provider's redirect
// with a matching state, exchanges the code with the PKCE verifier and returns
// the tokens. The listener is closed before it returns on every path.
func Authorize(ctx context.Context, req Request) (Tokens, error) {
	if req.Link == nil {
		return Tokens{}, ErrNoLink
	}
	if req.Gate != nil {
		release, err := req.Gate.Enter()
		if err != nil {
			return Tokens{}, err
		}
		defer release()
	}
	proof, err := newPKCE()
	if err != nil {
		return Tokens{}, err
	}
	state, err := randomToken(stateBytes)
	if err != nil {
		return Tokens{}, err
	}
	code, err := awaitCode(ctx, req, proof, state)
	if err != nil {
		return Tokens{}, err
	}
	form := url.Values{}
	form.Set("grant_type", "authorization_code")
	form.Set("code", code)
	form.Set("code_verifier", proof.verifier)
	if req.Resource != "" {
		form.Set("resource", req.Resource)
	}
	return exchange(ctx, clientOf(req.Client), req.Endpoint, form, ErrProviderRefused, ErrProviderRefused)
}

func awaitCode(ctx context.Context, req Request, proof pkce, state string) (string, error) {
	listener, err := (&net.ListenConfig{}).Listen(ctx, "tcp", net.JoinHostPort(loopbackIP, "0"))
	if err != nil {
		return "", errors.Join(ErrLoopbackBusy, err)
	}
	answers := make(chan answer, 1)
	_, port, err := net.SplitHostPort(listener.Addr().String())
	if err != nil {
		return "", errors.Join(ErrLoopbackBusy, listener.Close(), err)
	}
	hosts := []string{net.JoinHostPort(loopbackIP, port), net.JoinHostPort(loopbackName, port)}
	server := &http.Server{Handler: callbackHandler(state, hosts, answers, req.Pages), ReadHeaderTimeout: requestTimeout}
	served := make(chan struct{})
	go func() {
		defer close(served)
		if serveErr := server.Serve(listener); serveErr != nil && !errors.Is(serveErr, http.ErrServerClosed) {
			offer(answers, answer{err: errors.Join(ErrLoopbackBusy, serveErr)})
		}
	}()
	got, waitErr := waitForCode(ctx, req, proof, state, listener.Addr().String(), answers)
	settleAnswer(ctx, got)
	closeErr := server.Close()
	<-served
	err = errors.Join(waitErr, got.err)
	if closeErr != nil && !errors.Is(closeErr, net.ErrClosed) {
		err = errors.Join(err, closeErr)
	}
	return got.code, err
}

func settleAnswer(ctx context.Context, got answer) {
	if got.delivered == nil {
		return
	}
	timer := time.NewTimer(answerDrain)
	defer timer.Stop()
	select {
	case <-got.delivered:
	case <-timer.C:
		slog.Warn("the sign in page was not written before the listener closed")
	case <-ctx.Done():
	}
}

func waitForCode(ctx context.Context, req Request, proof pkce, state, addr string, answers <-chan answer) (answer, error) {
	authURL, err := authorizeURL(req.Endpoint, "http://"+addr+callbackPath, state, proof.challenge(), req.Resource)
	if err != nil {
		return answer{}, err
	}
	req.Link(authURL)

	wait := req.Wait
	if wait <= 0 {
		wait = DefaultWait
	}
	timer := time.NewTimer(wait)
	defer timer.Stop()
	select {
	case got := <-answers:
		return got, nil
	case <-timer.C:
		return answer{}, ErrFlowLate
	case <-ctx.Done():
		return answer{}, context.Cause(ctx)
	}
}

func callbackHandler(state string, hosts []string, answers chan<- answer, pages Pages) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.Method != http.MethodGet || request.URL.Path != callbackPath || !slices.Contains(hosts, request.Host) {
			http.NotFound(writer, request)
			return
		}
		query := request.URL.Query()
		if subtle.ConstantTimeCompare([]byte(query.Get("state")), []byte(state)) != 1 {
			writePage(writer, http.StatusBadRequest, pages.Failure)
			return
		}
		got := answerOf(query)
		got.delivered = make(chan struct{})
		offer(answers, got)
		if got.err != nil {
			writePage(writer, http.StatusBadRequest, pages.Failure)
		} else {
			writePage(writer, http.StatusOK, pages.Success)
		}
		close(got.delivered)
	})
}

func writePage(writer http.ResponseWriter, status int, text string) {
	body := "<!doctype html><meta charset=\"utf-8\"><p>" + html.EscapeString(text) + "</p>"
	header := writer.Header()
	header.Set("Content-Type", "text/html; charset=utf-8")
	header.Set("Content-Length", strconv.Itoa(len(body)))
	header.Set("Cache-Control", "no-store")
	header.Set("Content-Security-Policy", "default-src 'none'")
	header.Set("Referrer-Policy", "no-referrer")
	header.Set("X-Content-Type-Options", "nosniff")
	writer.WriteHeader(status)
	if _, err := io.WriteString(writer, body); err != nil {
		slog.Warn("the sign in page did not reach the browser", "err", err)
		return
	}
	if err := http.NewResponseController(writer).Flush(); err != nil {
		slog.Warn("the sign in page could not be flushed to the browser", "err", err)
	}
}

func answerOf(query url.Values) answer {
	if query.Get("error") != "" {
		return answer{err: ErrProviderRefused}
	}
	code := query.Get("code")
	if code == "" {
		return answer{err: ErrProviderRefused}
	}
	return answer{code: code}
}

func offer(answers chan<- answer, got answer) {
	select {
	case answers <- got:
	default:
	}
}

func authorizeURL(endpoint contracts.OAuthEndpoint, redirect, state, challenge, resource string) (string, error) {
	authURL, err := url.Parse(endpoint.AuthURL)
	if err != nil {
		return "", err
	}
	query := authURL.Query()
	query.Set("response_type", "code")
	query.Set("client_id", endpoint.ClientID)
	query.Set("redirect_uri", redirect)
	query.Set("state", state)
	query.Set("code_challenge", challenge)
	query.Set("code_challenge_method", challengeS256)
	query.Set("access_type", "offline")
	if len(endpoint.Scopes) > 0 {
		query.Set("scope", strings.Join(endpoint.Scopes, " "))
	}
	if resource != "" {
		query.Set("resource", resource)
	}
	authURL.RawQuery = query.Encode()
	return authURL.String(), nil
}

type tokenAnswer struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	ExpiresIn    int64  `json:"expires_in"`
}

func exchange(ctx context.Context, client *http.Client, endpoint contracts.OAuthEndpoint, form url.Values, refused, unnamed error) (Tokens, error) {
	form.Set("client_id", endpoint.ClientID)
	if endpoint.PublicClientSecret != "" {
		form.Set("client_secret", endpoint.PublicClientSecret)
	}
	return postToken(ctx, client, endpoint.TokenURL, form, refused, unnamed)
}

func postToken(ctx context.Context, client *http.Client, tokenURL string, form url.Values, refused, unnamed error) (Tokens, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, tokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return Tokens{}, err
	}
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	request.Header.Set("Accept", "application/json")
	response, err := client.Do(request)
	if err != nil {
		return Tokens{}, fmt.Errorf("%w: %w", ErrProviderUnavailable, err)
	}
	tokens, err := readTokens(response, refused, unnamed)
	return tokens, errors.Join(err, response.Body.Close())
}

type tokenError struct {
	Code string `json:"error"`
}

func readTokens(response *http.Response, refused, unnamed error) (Tokens, error) {
	if response.StatusCode != http.StatusOK {
		return Tokens{}, refusalOf(response, refused, unnamed)
	}
	var reply tokenAnswer
	if err := json.NewDecoder(io.LimitReader(response.Body, maxAnswerBytes)).Decode(&reply); err != nil {
		return Tokens{}, ErrNoAccessToken
	}
	if reply.AccessToken == "" {
		return Tokens{}, ErrNoAccessToken
	}
	tokens := Tokens{AccessToken: reply.AccessToken, RefreshToken: reply.RefreshToken}
	tokens.Expiry = time.Now().Add(lifetimeOf(reply.ExpiresIn))
	return tokens, nil
}

func lifetimeOf(expiresIn int64) time.Duration {
	if expiresIn <= 0 {
		return defaultLifetime
	}
	return time.Duration(expiresIn) * time.Second
}

func refusalOf(response *http.Response, refused, unnamed error) error {
	status := response.StatusCode
	if !isRefusalStatus(status) {
		return fmt.Errorf("%w: status %d", ErrProviderUnavailable, status)
	}
	if isRFCRefusal(status, codeOf(response.Body)) {
		return fmt.Errorf("%w: status %d", refused, status)
	}
	return fmt.Errorf("%w: status %d", unnamed, status)
}

func isRefusalStatus(status int) bool {
	return status == http.StatusBadRequest || status == http.StatusUnauthorized || status == http.StatusForbidden
}

func isRFCRefusal(status int, code string) bool {
	return (status == http.StatusBadRequest || status == http.StatusUnauthorized) && isRefusalCode(code)
}

func codeOf(body io.Reader) string {
	var reply tokenError
	if err := json.NewDecoder(io.LimitReader(body, maxAnswerBytes)).Decode(&reply); err != nil {
		return ""
	}
	return reply.Code
}

func isRefusalCode(code string) bool {
	switch code {
	case "invalid_grant", "invalid_client", "unauthorized_client":
		return true
	}
	return false
}

func clientOf(client *http.Client) *http.Client {
	if client != nil {
		return GuardRedirects(client)
	}
	return NewClient(requestTimeout, PublicAddress)
}
