// Package tlspolicytest gives the tests of the clients that use tlspolicy a TLS 1.2 only server.
package tlspolicytest

import (
	"context"
	"crypto/tls"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

const protocolRefusal = "protocol version not supported"

// LegacyServer starts an HTTPS server that accepts TLS 1.2 at most, closed when the test ends.
func LegacyServer(t testing.TB) *httptest.Server {
	t.Helper()
	server := httptest.NewUnstartedServer(http.NotFoundHandler())
	server.TLS = &tls.Config{MaxVersion: tls.VersionTLS12}
	server.StartTLS()
	t.Cleanup(server.Close)
	return server
}

// RefusedBy sends a GET to url through client and returns the error the request ends with.
func RefusedBy(t testing.TB, client *http.Client, url string) error {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, url, http.NoBody)
	if err != nil {
		t.Fatal(err)
	}
	response, err := client.Do(request)
	if response != nil {
		_ = response.Body.Close()
	}
	return err
}

// RequireProtocolRefusal fails the test unless err is the protocol version alert a TLS 1.2 only server sends.
func RequireProtocolRefusal(t testing.TB, err error) {
	t.Helper()
	if err == nil || !strings.Contains(err.Error(), protocolRefusal) {
		t.Fatalf("a server that speaks TLS 1.2 only must be refused with %q, got %v", protocolRefusal, err)
	}
}
