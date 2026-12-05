package manage

import (
	"crypto/tls"
	"net/http"
	"slices"
	"testing"
)

func TestLiveProberSpeaksTLS13Only(t *testing.T) {
	transport, ok := liveProber().client.Transport.(*http.Transport)
	if !ok || transport.TLSClientConfig == nil {
		t.Fatalf("setup probe transport = %#v, want the third-party TLS policy", transport)
	}
	if transport.TLSClientConfig.MinVersion != tls.VersionTLS13 {
		t.Fatalf("setup probe MinVersion = %#x, want TLS 1.3", transport.TLSClientConfig.MinVersion)
	}
	want := []tls.CurveID{tls.X25519MLKEM768, tls.X25519}
	if !slices.Equal(transport.TLSClientConfig.CurvePreferences, want) {
		t.Fatalf("setup probe curves = %v, want %v", transport.TLSClientConfig.CurvePreferences, want)
	}
}
