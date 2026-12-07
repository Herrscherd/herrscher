package oauthflow

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"
)

func staleTokens(refresh string) Tokens {
	return Tokens{AccessToken: "AT-old", RefreshToken: refresh, Expiry: time.Now().Add(-time.Minute)}
}

func freshTokens() Tokens {
	return Tokens{AccessToken: "AT-live", RefreshToken: goodRefresh, Expiry: time.Now().Add(time.Hour)}
}

func TestRefresherRefreshesAStaleTokenOnceForConcurrentCallers(t *testing.T) {
	provider := newFakeProvider(t)
	store := newMemoryStore()
	store.slots["drive.one"] = staleTokens(goodRefresh)
	refresher := NewRefresher(store, loopbackClient())

	const callers = 16
	var group sync.WaitGroup
	results := make([]string, callers)
	errs := make([]error, callers)
	for index := range callers {
		group.Add(1)
		go func() {
			defer group.Done()
			results[index], errs[index] = refresher.AccessFor(context.Background(), "drive.one", provider.endpoint())
		}()
	}
	group.Wait()

	for index := range callers {
		if errs[index] != nil {
			t.Fatalf("caller %d: %v", index, errs[index])
		}
		if results[index] != results[0] {
			t.Fatalf("caller %d got %q, caller 0 got %q", index, results[index], results[0])
		}
	}
	if _, refreshes := provider.counts(); refreshes != 1 {
		t.Fatalf("%d refresh exchanges for one stale token, want 1", refreshes)
	}
	if store.saves != 1 {
		t.Fatalf("%d saves, want 1", store.saves)
	}
}

func TestRefresherLeavesAFreshTokenAlone(t *testing.T) {
	provider := newFakeProvider(t)
	store := newMemoryStore()
	store.slots["drive.one"] = freshTokens()
	access, err := NewRefresher(store, loopbackClient()).AccessFor(context.Background(), "drive.one", provider.endpoint())
	if err != nil {
		t.Fatalf("Access: %v", err)
	}
	if access != "AT-live" {
		t.Fatalf("Access = %q, want the stored access token", access)
	}
	if _, refreshes := provider.counts(); refreshes != 0 {
		t.Fatalf("%d refreshes of a fresh token, want 0", refreshes)
	}
}

func TestRefusedRefreshAsksToReconnectOnlyThatInstance(t *testing.T) {
	provider := newFakeProvider(t)
	provider.refuse = true
	store := newMemoryStore()
	store.slots["drive.revoked"] = staleTokens(goodRefresh)
	store.slots["drive.fine"] = freshTokens()
	refresher := NewRefresher(store, loopbackClient())

	_, err := refresher.AccessFor(context.Background(), "drive.revoked", provider.endpoint())
	if !errors.Is(err, ErrReconnect) {
		t.Fatalf("Access of the revoked instance = %v, want ErrReconnect", err)
	}
	if strings.Contains(err.Error(), "AT-") || strings.Contains(err.Error(), goodRefresh) {
		t.Fatalf("the refusal names a token: %v", err)
	}
	if _, err := refresher.AccessFor(context.Background(), "drive.fine", provider.endpoint()); err != nil {
		t.Fatalf("Access of the other instance: %v", err)
	}
}

func TestRefresherAsksToSignInWhenNoTokensAreHeld(t *testing.T) {
	provider := newFakeProvider(t)
	_, err := NewRefresher(newMemoryStore(), loopbackClient()).AccessFor(context.Background(), "drive.new", provider.endpoint())
	if !errors.Is(err, ErrNoTokens) {
		t.Fatalf("Access = %v, want ErrNoTokens", err)
	}
}

func TestStaleTokenWithoutRefreshTokenAsksToReconnect(t *testing.T) {
	provider := newFakeProvider(t)
	store := newMemoryStore()
	store.slots["drive.one"] = staleTokens("")
	_, err := NewRefresher(store, loopbackClient()).AccessFor(context.Background(), "drive.one", provider.endpoint())
	if !errors.Is(err, ErrReconnect) {
		t.Fatalf("Access = %v, want ErrReconnect", err)
	}
}

func TestRefreshKeepsTheRefreshTokenWhenTheProviderDoesNotRotateIt(t *testing.T) {
	provider := newFakeProvider(t)
	store := newMemoryStore()
	store.slots["drive.one"] = staleTokens(goodRefresh)
	if _, err := NewRefresher(store, loopbackClient()).AccessFor(context.Background(), "drive.one", provider.endpoint()); err != nil {
		t.Fatalf("Access: %v", err)
	}
	if got := store.slots["drive.one"].RefreshToken; got != goodRefresh {
		t.Fatalf("refresh token after refresh = %q, want the one kept", got)
	}
}

func TestTokensPrintNoValue(t *testing.T) {
	tokens := freshTokens()
	if text := tokens.String(); strings.Contains(text, tokens.AccessToken) || strings.Contains(text, tokens.RefreshToken) {
		t.Fatalf("Tokens prints a value: %s", text)
	}
}

func TestRefusedRefreshDropsTheTokensOfThatInstanceUntilItSignsInAgain(t *testing.T) {
	provider := newFakeProvider(t)
	provider.refuse = true
	store := newMemoryStore()
	store.slots["drive.revoked"] = staleTokens(goodRefresh)
	refresher := NewRefresher(store, loopbackClient())

	if _, err := refresher.AccessFor(context.Background(), "drive.revoked", provider.endpoint()); !errors.Is(err, ErrReconnect) {
		t.Fatalf("first Access = %v, want ErrReconnect", err)
	}
	if _, held := store.slots["drive.revoked"]; held {
		t.Fatal("the tokens of the refused instance are still held")
	}
	if _, err := refresher.AccessFor(context.Background(), "drive.revoked", provider.endpoint()); !errors.Is(err, ErrNoTokens) {
		t.Fatalf("second Access = %v, want ErrNoTokens", err)
	}
	if _, refreshes := provider.counts(); refreshes != 1 {
		t.Fatalf("refresh calls = %d, want one: the refused instance is not asked again", refreshes)
	}
}

func TestTransientRefreshFailureKeepsTheTokens(t *testing.T) {
	cases := []struct {
		name   string
		status int
		body   string
	}{
		{"service unavailable", http.StatusServiceUnavailable, `{"error":"temporarily_unavailable"}`},
		{"rate limited", http.StatusTooManyRequests, `{"error":"slow_down"}`},
		{"server error with an unreadable body", http.StatusInternalServerError, `<html>oops</html>`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			provider := newFakeProvider(t)
			provider.failing = true
			provider.status = tc.status
			provider.body = tc.body
			store := newMemoryStore()
			store.slots["drive.one"] = staleTokens(goodRefresh)

			_, err := NewRefresher(store, loopbackClient()).AccessFor(context.Background(), "drive.one", provider.endpoint())
			if !errors.Is(err, ErrProviderUnavailable) {
				t.Fatalf("Access = %v, want ErrProviderUnavailable", err)
			}
			if errors.Is(err, ErrReconnect) {
				t.Fatalf("Access = %v: a transient failure asks to sign in again", err)
			}
			held, ok := store.slots["drive.one"]
			if !ok || held.RefreshToken != goodRefresh {
				t.Fatalf("the tokens after a transient failure = %v, want the refresh token kept", held)
			}
			if store.saves != 0 {
				t.Fatalf("%d saves after a transient failure, want none", store.saves)
			}
		})
	}
}

func TestRefusalsNamingTheirReasonDropTheTokensOfThatInstance(t *testing.T) {
	cases := []struct {
		name   string
		status int
		body   string
	}{
		{"invalid grant", http.StatusBadRequest, `{"error":"invalid_grant"}`},
		{"invalid client", http.StatusUnauthorized, `{"error":"invalid_client"}`},
		{"unauthorized client", http.StatusBadRequest, `{"error":"unauthorized_client"}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			provider := newFakeProvider(t)
			provider.failing = true
			provider.status = tc.status
			provider.body = tc.body
			store := newMemoryStore()
			store.slots["drive.one"] = staleTokens(goodRefresh)

			_, err := NewRefresher(store, loopbackClient()).AccessFor(context.Background(), "drive.one", provider.endpoint())
			if !errors.Is(err, ErrReconnect) {
				t.Fatalf("Access = %v, want ErrReconnect", err)
			}
			if _, held := store.slots["drive.one"]; held {
				t.Fatal("the tokens of the refused instance are still held")
			}
		})
	}
}

func TestUnnamedRefusalsKeepTheTokensAndMarkTheInstanceOnce(t *testing.T) {
	cases := []struct {
		name   string
		status int
		body   string
	}{
		{"unauthorized without a body", http.StatusUnauthorized, ""},
		{"forbidden without a JSON body", http.StatusForbidden, "<html>forbidden</html>"},
		{"forbidden with a code the RFC does not name", http.StatusForbidden, `{"error":"access_denied"}`},
		{"bad request with another code", http.StatusBadRequest, `{"error":"unsupported_grant_type"}`},
		{"bad request with an unreadable body", http.StatusBadRequest, `<html>oops</html>`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			provider := newFakeProvider(t)
			provider.failing = true
			provider.status = tc.status
			provider.body = tc.body
			store := newMemoryStore()
			store.slots["drive.one"] = staleTokens(goodRefresh)
			checkUnnamedRefusalMarksOnce(t, provider, store, NewRefresher(store, loopbackClient()))
		})
	}
}

func checkUnnamedRefusalMarksOnce(t *testing.T, provider *fakeProvider, store *memoryStore, refresher *Refresher) {
	t.Helper()
	_, err := refresher.AccessFor(context.Background(), "drive.one", provider.endpoint())
	if !errors.Is(err, ErrNeedsSignIn) {
		t.Fatalf("first Access = %v, want ErrNeedsSignIn", err)
	}
	if errors.Is(err, ErrReconnect) {
		t.Fatal("an unnamed refusal asks to erase the tokens")
	}
	held, ok := store.slots["drive.one"]
	if !ok || held.RefreshToken != goodRefresh || !held.NeedsSignIn {
		t.Fatalf("the tokens after an unnamed refusal = %v, want them kept and marked to sign in again", held)
	}
	if _, err := refresher.AccessFor(context.Background(), "drive.one", provider.endpoint()); !errors.Is(err, ErrNeedsSignIn) {
		t.Fatalf("second Access = %v, want ErrNeedsSignIn", err)
	}
	if _, refreshes := provider.counts(); refreshes != 1 {
		t.Fatalf("%d refresh calls, want one: a marked instance is not asked again", refreshes)
	}
}

func TestRemoveWaitsForARefreshInFlightAndLeavesNoTokens(t *testing.T) {
	cases := []struct {
		name    string
		failing bool
		status  int
		body    string
		want    error
	}{
		{"refresh that succeeds", false, 0, "", nil},
		{"unnamed refusal", true, http.StatusForbidden, "<html>blocked</html>", ErrNeedsSignIn},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			provider := newFakeProvider(t)
			provider.gate = make(chan struct{})
			provider.entered = make(chan struct{}, 1)
			release := sync.OnceFunc(func() { close(provider.gate) })
			t.Cleanup(release)
			provider.failing = tc.failing
			provider.status = tc.status
			provider.body = tc.body
			store := newMemoryStore()
			store.slots["drive.one"] = staleTokens(goodRefresh)
			refresher := NewRefresher(store, loopbackClient())
			ctx := context.Background()

			accessed := make(chan error, 1)
			go func() {
				_, err := refresher.AccessFor(ctx, "drive.one", provider.endpoint())
				accessed <- err
			}()
			within(t, provider.entered)
			forgotten := make(chan error, 1)
			go func() {
				forgotten <- refresher.Forget(ctx, "drive.one")
			}()
			select {
			case err := <-forgotten:
				t.Fatalf("Forget returned %v while the refresh was in flight: it did not wait for it", err)
			case <-time.After(200 * time.Millisecond):
			}

			release()
			if err := within(t, accessed); !errors.Is(err, tc.want) && (tc.want != nil || err != nil) {
				t.Fatalf("Access = %v, want %v", err, tc.want)
			}
			if err := within(t, forgotten); err != nil {
				t.Fatalf("Forget: %v", err)
			}
			if _, held := store.slots["drive.one"]; held {
				t.Fatal("tokens of the removed instance held after the refresh ended")
			}
		})
	}
}

func TestAnUnreadableAnswerNamesNoByteOfItsBody(t *testing.T) {
	provider := newFakeProvider(t)
	provider.failing = true
	provider.status = http.StatusOK
	provider.body = `SECRET-PROVIDER-BYTES`
	store := newMemoryStore()
	store.slots["drive.one"] = staleTokens(goodRefresh)

	_, err := NewRefresher(store, loopbackClient()).AccessFor(context.Background(), "drive.one", provider.endpoint())
	if !errors.Is(err, ErrNoAccessToken) {
		t.Fatalf("Access = %v, want ErrNoAccessToken", err)
	}
	if text := err.Error(); strings.Contains(text, "SECRET") || strings.Contains(text, "invalid character") {
		t.Fatalf("the error names the provider's answer: %q", text)
	}
}

func TestACancelledRemoveDoesNotWaitForARefreshInFlight(t *testing.T) {
	provider := newFakeProvider(t)
	provider.gate = make(chan struct{})
	provider.entered = make(chan struct{}, 1)
	release := sync.OnceFunc(func() { close(provider.gate) })
	t.Cleanup(release)
	store := newMemoryStore()
	store.slots["drive.one"] = staleTokens(goodRefresh)
	refresher := NewRefresher(store, loopbackClient())

	accessed := make(chan error, 1)
	go func() {
		_, err := refresher.AccessFor(context.Background(), "drive.one", provider.endpoint())
		accessed <- err
	}()
	within(t, provider.entered)
	ctx, cancel := context.WithCancel(context.Background())
	forgotten := make(chan error, 1)
	go func() {
		forgotten <- refresher.Forget(ctx, "drive.one")
	}()
	cancel()
	select {
	case err := <-forgotten:
		if !errors.Is(err, ErrTokensBusy) || !errors.Is(err, context.Canceled) {
			t.Fatalf("cancelled Forget = %v, want ErrTokensBusy and context.Canceled", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("a cancelled remove kept waiting for the refresh in flight")
	}
	if _, held := store.slots["drive.one"]; !held {
		t.Fatal("a cancelled remove dropped the tokens")
	}
	release()
	if err := within(t, accessed); err != nil {
		t.Fatalf("Access = %v", err)
	}
}

func TestACancelledContextNeverTakesTheSlot(t *testing.T) {
	store := newMemoryStore()
	refresher := NewRefresher(store, loopbackClient())
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	for range 200 {
		store.slots["drive.one"] = freshTokens()
		if err := refresher.Forget(ctx, "drive.one"); !errors.Is(err, ErrTokensBusy) {
			t.Fatalf("Forget with a cancelled context = %v, want ErrTokensBusy", err)
		}
		if _, held := store.slots["drive.one"]; !held {
			t.Fatal("a cancelled remove dropped the tokens")
		}
	}
}
