package oauthflow

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func loopbackClient() *http.Client {
	return NewClient(requestTimeout, AnyAddress)
}

func tlsServerOffering(t *testing.T, curves []tls.CurveID) (*httptest.Server, <-chan tls.ConnectionState) {
	t.Helper()
	seen := make(chan tls.ConnectionState, 1)
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		select {
		case seen <- *request.TLS:
		default:
		}
		writer.WriteHeader(http.StatusOK)
	}))
	server.TLS = &tls.Config{MinVersion: tls.VersionTLS13, CurvePreferences: curves}
	server.StartTLS()
	t.Cleanup(server.Close)
	return server, seen
}

func trustingOAuthClient(t *testing.T, server *httptest.Server) *http.Client {
	t.Helper()
	client := loopbackClient()
	pool := x509.NewCertPool()
	pool.AddCert(server.Certificate())
	transport, ok := client.Transport.(*http.Transport)
	if !ok {
		t.Fatalf("the OAuth client transport is %T, want an *http.Transport", client.Transport)
	}
	transport.TLSClientConfig.RootCAs = pool
	return client
}

func getThroughOAuthClient(t *testing.T, server *httptest.Server) {
	t.Helper()
	request, err := http.NewRequestWithContext(context.Background(), http.MethodGet, server.URL, http.NoBody)
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	response, err := trustingOAuthClient(t, server).Do(request)
	if err != nil {
		t.Fatalf("the OAuth client could not reach the provider: %v", err)
	}
	if err := response.Body.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}
}

func TestOAuthClientNegotiatesTLS13WithTheHybridCurveOfThePolicy(t *testing.T) {
	server, seen := tlsServerOffering(t, []tls.CurveID{tls.X25519MLKEM768})
	getThroughOAuthClient(t, server)
	state := within(t, seen)
	if state.Version != tls.VersionTLS13 {
		t.Fatalf("TLS version %x, want TLS 1.3", state.Version)
	}
	if state.CurveID != tls.X25519MLKEM768 {
		t.Fatalf("negotiated curve %v, want X25519MLKEM768", state.CurveID)
	}
}

func TestOAuthClientKeepsTheX25519FallbackOfThePolicy(t *testing.T) {
	server, seen := tlsServerOffering(t, []tls.CurveID{tls.X25519})
	getThroughOAuthClient(t, server)
	if state := within(t, seen); state.CurveID != tls.X25519 {
		t.Fatalf("negotiated curve %v, want the X25519 fallback", state.CurveID)
	}
}

func TestOAuthClientOffersOnlyThePolicyCurves(t *testing.T) {
	server, _ := tlsServerOffering(t, []tls.CurveID{tls.CurveP256})
	request, err := http.NewRequestWithContext(context.Background(), http.MethodGet, server.URL, http.NoBody)
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	response, err := trustingOAuthClient(t, server).Do(request)
	if err == nil {
		if closeErr := response.Body.Close(); closeErr != nil {
			t.Fatalf("close: %v", closeErr)
		}
		t.Fatal("the OAuth client negotiated a curve outside the third-party policy")
	}
	if !strings.Contains(err.Error(), "remote error: tls: handshake failure") {
		t.Fatalf("the refusal is %v, want the handshake failure of a server with no common curve", err)
	}
}
