package host

import (
	"crypto/tls"
	"net/http"
	"slices"
	"testing"
	"time"
)

func TestThirdPartyHTTPClientFollowsTheThirdPartyPolicy(t *testing.T) {
	client := ThirdPartyHTTPClient(time.Second)
	transport, ok := client.Transport.(*http.Transport)
	if !ok || transport.TLSClientConfig == nil {
		t.Fatalf("transport = %T, want an *http.Transport with TLS settings", client.Transport)
	}
	cfg := transport.TLSClientConfig
	if cfg.MinVersion != tls.VersionTLS13 || !slices.Equal(cfg.CurvePreferences, []tls.CurveID{tls.X25519MLKEM768, tls.X25519}) {
		t.Fatalf("TLS settings = min %x curves %v, want TLS 1.3 with ML-KEM then X25519", cfg.MinVersion, cfg.CurvePreferences)
	}
	if client.Timeout != time.Second {
		t.Fatalf("timeout = %v, want 1s", client.Timeout)
	}
}
