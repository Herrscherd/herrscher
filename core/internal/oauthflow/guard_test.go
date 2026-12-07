package oauthflow

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"
	"time"
)

func TestPublicAddressAdmitsOnlyPublishedAddresses(t *testing.T) {
	cases := map[string]bool{
		"93.184.216.34":    true,
		"2606:4700::1111":  true,
		"127.0.0.1":        false,
		"::1":              false,
		"10.0.0.1":         false,
		"172.16.0.1":       false,
		"192.168.1.1":      false,
		"100.64.0.1":       false,
		"169.254.10.20":    false,
		"fe80::1":          false,
		"198.18.0.1":       false,
		"224.0.0.1":        false,
		"0.0.0.0":          false,
		"::ffff:127.0.0.1": false,
		"::ffff:10.1.2.3":  false,
	}
	for address, want := range cases {
		if got := PublicAddress(netip.MustParseAddr(address)); got != want {
			t.Errorf("PublicAddress(%s) = %v, want %v", address, got, want)
		}
	}
}

func TestNewClientRefusesToConnectToAForbiddenAddress(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(server.Close)
	request, err := http.NewRequestWithContext(context.Background(), http.MethodGet, server.URL, http.NoBody)
	if err != nil {
		t.Fatal(err)
	}
	response, err := NewClient(time.Second, PublicAddress).Do(request)
	if err == nil {
		if closeErr := response.Body.Close(); closeErr != nil {
			t.Error(closeErr)
		}
		t.Fatal("the client connected to a loopback address")
	}
	if !errors.Is(err, ErrForbiddenAddress) {
		t.Fatalf("the refusal = %v, want ErrForbiddenAddress", err)
	}
}

func TestNewClientConnectsToTheAddressesTheDialingAdmits(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(server.Close)
	request, err := http.NewRequestWithContext(context.Background(), http.MethodGet, server.URL, http.NoBody)
	if err != nil {
		t.Fatal(err)
	}
	response, err := NewClient(time.Second, AnyAddress).Do(request)
	if err != nil {
		t.Fatalf("the client refused an admitted address: %v", err)
	}
	if err = response.Body.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestNewClientNeverGoesThroughAProxy(t *testing.T) {
	transport, ok := NewClient(time.Second, PublicAddress).Transport.(*http.Transport)
	if !ok {
		t.Fatal("the OAuth client transport is not an *http.Transport")
	}
	if transport.Proxy != nil {
		t.Fatal("the OAuth client goes through a proxy, so the checked address is not the connected one")
	}
}

func TestGuardRedirectsRefusesARedirectToPlainHTTP(t *testing.T) {
	client := GuardRedirects(&http.Client{})
	insecure, err := http.NewRequestWithContext(context.Background(), http.MethodGet, "http://auth.example/token", http.NoBody)
	if err != nil {
		t.Fatal(err)
	}
	if err = client.CheckRedirect(insecure, nil); !errors.Is(err, ErrInsecureRedirect) {
		t.Fatalf("redirect to http = %v, want ErrInsecureRedirect", err)
	}
	secure, err := http.NewRequestWithContext(context.Background(), http.MethodGet, "https://auth.example/token", http.NoBody)
	if err != nil {
		t.Fatal(err)
	}
	if err = client.CheckRedirect(secure, nil); err != nil {
		t.Fatalf("redirect to https = %v, want it followed", err)
	}
}

func TestGuardRedirectsLeavesTheClientItWasGivenUntouched(t *testing.T) {
	original := &http.Client{}
	guarded := GuardRedirects(original)
	if original.CheckRedirect != nil {
		t.Fatal("GuardRedirects changed the client it was given")
	}
	if guarded == original {
		t.Fatal("GuardRedirects returned the client it was given instead of a copy")
	}
}

func TestLifetimeOfAnAbsentExpiryIsTheDefaultHour(t *testing.T) {
	if got := lifetimeOf(0); got != time.Hour {
		t.Fatalf("lifetimeOf(0) = %v, want one hour", got)
	}
	if got := lifetimeOf(-5); got != time.Hour {
		t.Fatalf("lifetimeOf(-5) = %v, want one hour", got)
	}
	if got := lifetimeOf(90); got != 90*time.Second {
		t.Fatalf("lifetimeOf(90) = %v, want 90s", got)
	}
}

func TestReplaceWritesTheTokensTheSlotServesNext(t *testing.T) {
	store := newMemoryStore()
	store.slots["drive.one"] = staleTokens(goodRefresh)
	refresher := NewRefresher(store, loopbackClient())
	fresh := Tokens{AccessToken: "AT-new", RefreshToken: "RT-new", Expiry: time.Now().Add(time.Hour)}
	if err := refresher.Replace(context.Background(), "drive.one", fresh); err != nil {
		t.Fatalf("Replace: %v", err)
	}
	provider := newFakeProvider(t)
	access, err := refresher.AccessFor(context.Background(), "drive.one", provider.endpoint())
	if err != nil {
		t.Fatalf("AccessFor after Replace: %v", err)
	}
	if access != "AT-new" {
		t.Fatalf("AccessFor after Replace = %q, want the replaced access token", access)
	}
	if _, refreshes := provider.counts(); refreshes != 0 {
		t.Fatalf("%d refresh calls after Replace, want none: the replaced tokens are fresh", refreshes)
	}
}

func TestForcedRenewalRefreshesAFreshToken(t *testing.T) {
	provider := newFakeProvider(t)
	store := newMemoryStore()
	store.slots["drive.one"] = Tokens{AccessToken: "AT-rejected", RefreshToken: goodRefresh, Expiry: time.Now().Add(time.Hour)}
	refresher := NewRefresher(store, loopbackClient())
	access, err := refresher.Renew(context.Background(), "drive.one", provider.endpoint(), "", true)
	if err != nil {
		t.Fatalf("forced Renew: %v", err)
	}
	if access == "AT-rejected" {
		t.Fatal("a forced renewal returned the token the server refused")
	}
	if _, refreshes := provider.counts(); refreshes != 1 {
		t.Fatalf("%d refresh calls after a forced renewal, want one", refreshes)
	}
}
