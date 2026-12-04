package manage

import (
	"crypto/tls"
	"net/http"
	"testing"
)

func TestLiveProberSpeaksTLS13Only(t *testing.T) {
	transport, ok := liveProber().client.Transport.(*http.Transport)
	if !ok || transport.TLSClientConfig == nil || transport.TLSClientConfig.MinVersion != tls.VersionTLS13 {
		t.Fatalf("setup probe transport = %#v, want the third-party TLS 1.3 policy", liveProber().client.Transport)
	}
}
