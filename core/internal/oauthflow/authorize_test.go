package oauthflow

import (
	"context"
	"errors"
	"net"
	"net/url"
	"strings"
	"testing"
	"time"
)

func listenedAt(t *testing.T, link string) string {
	t.Helper()
	authURL, err := url.Parse(link)
	if err != nil {
		t.Fatalf("authorization URL: %v", err)
	}
	return authURL.Query().Get("redirect_uri")
}

func assertNotListening(t *testing.T, redirect string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	addr := strings.TrimPrefix(strings.TrimSuffix(redirect, callbackPath), "http://")
	conn, err := (&net.Dialer{}).DialContext(ctx, "tcp", addr)
	if err == nil {
		if closeErr := conn.Close(); closeErr != nil {
			t.Errorf("the probe connection could not be closed: %v", closeErr)
		}
		t.Fatalf("the loopback %s still listens after the sign in ended", addr)
	}
}

func TestAuthorizeExchangesTheCodeWithPKCE(t *testing.T) {
	provider := newFakeProvider(t)
	var redirect string
	tokens, err := Authorize(context.Background(), Request{
		Endpoint: provider.endpoint(),
		Link: func(link string) {
			redirect = listenedAt(t, link)
			provider.browser(link, url.Values{"code": {goodCode}})
		},
	})
	if err != nil {
		t.Fatalf("Authorize: %v", err)
	}
	if tokens.AccessToken != "AT-1" || tokens.RefreshToken != goodRefresh || tokens.Expiry.IsZero() {
		t.Fatalf("tokens = %v, want the access token of the first exchange, the refresh token and an expiry", tokens)
	}
	assertNotListening(t, redirect)
}

func TestAuthorizeRefusesAStateThatIsNotOurs(t *testing.T) {
	provider := newFakeProvider(t)
	var redirect string
	_, err := Authorize(context.Background(), Request{
		Endpoint: provider.endpoint(),
		Link: func(link string) {
			redirect = listenedAt(t, link)
			provider.browser(link, url.Values{"code": {goodCode}, "state": {"forged"}})
		},
	})
	if !errors.Is(err, ErrStateMismatch) {
		t.Fatalf("Authorize error = %v, want ErrStateMismatch", err)
	}
	if exchanges, _ := provider.counts(); exchanges != 0 {
		t.Fatalf("a code answered with a foreign state was exchanged %d times", exchanges)
	}
	assertNotListening(t, redirect)
}

func TestAuthorizeReportsTheProviderRefusal(t *testing.T) {
	provider := newFakeProvider(t)
	_, err := Authorize(context.Background(), Request{
		Endpoint: provider.endpoint(),
		Link: func(link string) {
			provider.browser(link, url.Values{"error": {"access_denied"}})
		},
	})
	if !errors.Is(err, ErrProviderRefused) {
		t.Fatalf("Authorize error = %v, want ErrProviderRefused", err)
	}
}

func TestAuthorizeRefusesAnExchangeWithAWrongVerifier(t *testing.T) {
	provider := newFakeProvider(t)
	_, err := Authorize(context.Background(), Request{
		Endpoint: provider.endpoint(),
		Link: func(link string) {
			provider.forged = "not-the-challenge-of-this-sign-in"
			provider.browser(link, url.Values{"code": {goodCode}})
		},
	})
	if !errors.Is(err, ErrProviderRefused) {
		t.Fatalf("Authorize error = %v, want ErrProviderRefused", err)
	}
}

func TestAuthorizeTimesOutAndClosesTheListener(t *testing.T) {
	provider := newFakeProvider(t)
	var redirect string
	_, err := Authorize(context.Background(), Request{
		Endpoint: provider.endpoint(),
		Wait:     50 * time.Millisecond,
		Link: func(link string) {
			redirect = listenedAt(t, link)
		},
	})
	if !errors.Is(err, ErrFlowLate) {
		t.Fatalf("Authorize error = %v, want ErrFlowLate", err)
	}
	assertNotListening(t, redirect)
}

func TestAuthorizeStopsOnCancelAndClosesTheListener(t *testing.T) {
	provider := newFakeProvider(t)
	ctx, cancel := context.WithCancel(context.Background())
	var redirect string
	_, err := Authorize(ctx, Request{
		Endpoint: provider.endpoint(),
		Link: func(link string) {
			redirect = listenedAt(t, link)
			cancel()
		},
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("Authorize error = %v, want context.Canceled", err)
	}
	assertNotListening(t, redirect)
}

func TestAuthorizeNeedsALinkToShow(t *testing.T) {
	_, err := Authorize(context.Background(), Request{Endpoint: newFakeProvider(t).endpoint()})
	if !errors.Is(err, ErrNoLink) {
		t.Fatalf("Authorize error = %v, want ErrNoLink", err)
	}
}

func TestAuthorizeNeverPrintsTheTokens(t *testing.T) {
	provider := newFakeProvider(t)
	tokens, err := Authorize(context.Background(), Request{
		Endpoint: provider.endpoint(),
		Link: func(link string) {
			provider.browser(link, url.Values{"code": {goodCode}})
		},
	})
	if err != nil {
		t.Fatalf("Authorize: %v", err)
	}
	if strings.Contains(tokens.String(), tokens.AccessToken) || strings.Contains(tokens.String(), tokens.RefreshToken) {
		t.Fatalf("Tokens prints a token: %s", tokens.String())
	}
}
