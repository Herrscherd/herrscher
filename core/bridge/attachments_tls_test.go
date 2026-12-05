package bridge

import (
	"crypto/tls"
	"errors"
	"net/http"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/tlspolicy/tlspolicytest"
)

type foreignRoundTripper struct{}

func (foreignRoundTripper) RoundTrip(*http.Request) (*http.Response, error) {
	return nil, errors.New("not reached")
}

func TestAnAttachmentFetchRefusesAServerThatSpeaksTLS12Only(t *testing.T) {
	client, err := pinnedClient(&http.Client{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	tlspolicytest.RequireProtocolRefusal(t, tlspolicytest.RefusedBy(t, client, tlspolicytest.LegacyServer(t, &tls.Config{MaxVersion: tls.VersionTLS12}).URL))
}

func TestAnAttachmentClientWhoseTransportCannotBePinnedIsRefused(t *testing.T) {
	client, err := pinnedClient(&http.Client{Transport: foreignRoundTripper{}}, nil)
	if !errors.Is(err, errUnpinnableTransport) {
		t.Fatalf("a transport that is not an *http.Transport must be refused with errUnpinnableTransport, got client %v and error %v", client, err)
	}
}
