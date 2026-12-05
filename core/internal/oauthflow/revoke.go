package oauthflow

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

var (
	// ErrRevocationNotConfirmed reports a revocation the provider did not confirm, or that could not be asked: the tokens are dropped all the same, and the operator revokes them in the provider's account.
	ErrRevocationNotConfirmed = errors.New("the provider did not confirm the revocation of the tokens")
	// ErrRevocationURL reports a revocation endpoint that is not an https URL with a host, to which the host sends no token.
	ErrRevocationURL = errors.New("the revocation endpoint is not an https URL with a host")
)

// Revoke asks the provider of endpoint to revoke the refresh token of tokens, or its access token when it holds no refresh token, as RFC 7009 describes it, and returns nil only when the provider answers 200.
func Revoke(ctx context.Context, client *http.Client, endpoint contracts.OAuthEndpoint, tokens Tokens) error {
	if !revocableURL(endpoint.RevocationURL) {
		return ErrRevocationURL
	}
	token, hint := tokens.revocable()
	if token == "" {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, revokeTimeout)
	defer cancel()
	form := url.Values{}
	form.Set("token", token)
	form.Set("token_type_hint", hint)
	form.Set("client_id", endpoint.ClientID)
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint.RevocationURL, strings.NewReader(form.Encode()))
	if err != nil {
		return ErrRevocationNotConfirmed
	}
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	response, err := withoutRedirects(clientOf(client)).Do(request)
	if err != nil {
		return ErrRevocationNotConfirmed
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, maxAnswerBytes))
		return ErrRevocationNotConfirmed
	}
	return nil
}

func (t Tokens) revocable() (string, string) {
	if t.RefreshToken != "" {
		return t.RefreshToken, "refresh_token"
	}
	return t.AccessToken, "access_token"
}

func revocableURL(raw string) bool {
	parsed, err := url.Parse(raw)
	return err == nil && parsed.Scheme == "https" && parsed.Host != ""
}

func withoutRedirects(client *http.Client) *http.Client {
	copied := *client
	copied.CheckRedirect = func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}
	return &copied
}
