// Package tlspolicytest gives the tests of the clients that use tlspolicy a server that speaks TLS 1.2 only.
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

const (
	protocolRefusal = "protocol version not supported"
	requestTimeout  = 10 * time.Second
)

// LegacyServer starts an HTTPS server with the given TLS settings, closed when the test ends.
func LegacyServer(tb testing.TB, config *tls.Config) *httptest.Server {
	tb.Helper()
	server := httptest.NewUnstartedServer(http.NotFoundHandler())
	server.TLS = config
	server.StartTLS()
	tb.Cleanup(server.Close)
	return server
}

// RefusedBy sends a GET to url through client and returns the error the request ends with.
func RefusedBy(tb testing.TB, client *http.Client, url string) error {
	tb.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), requestTimeout)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, url, http.NoBody)
	if err != nil {
		tb.Fatal(err)
	}
	response, err := client.Do(request)
	if response != nil {
		if closeErr := response.Body.Close(); closeErr != nil {
			tb.Logf("close response body: %v", closeErr)
		}
	}
	return err
}

// RequireProtocolRefusal fails the test unless err is the protocol version alert a TLS 1.2 only server sends.
func RequireProtocolRefusal(tb testing.TB, err error) {
	tb.Helper()
	if err == nil || !strings.Contains(err.Error(), protocolRefusal) {
		tb.Fatalf("a server that speaks TLS 1.2 only must be refused with %q, got %v", protocolRefusal, err)
	}
}
