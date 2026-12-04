package host

import (
	"crypto/tls"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	natsserver "github.com/nats-io/nats-server/v2/server"
	"github.com/nats-io/nats.go"

	"github.com/Herrscherd/herrscher/core/internal/tlspolicy/tlspolicytest"
)

func TestNATSURLAsksForTLSOnlyForATLSScheme(t *testing.T) {
	cases := map[string]bool{
		"nats://127.0.0.1:4222":                       false,
		"127.0.0.1:4222":                              false,
		"ws://127.0.0.1:8080":                         false,
		"tls://nats.example:4222":                     true,
		"TLS://nats.example:4222":                     true,
		"wss://nats.example:443":                      true,
		"nats://a.example:4222, tls://b.example:4222": true,
	}
	for url, want := range cases {
		if got := natsURLAsksForTLS(url); got != want {
			t.Errorf("natsURLAsksForTLS(%q) = %v, want %v", url, got, want)
		}
	}
}

func TestNATSTLSOptionsApplyTheThirdPartyPolicy(t *testing.T) {
	options := nats.GetDefaultOptions()
	for _, option := range natsTLSOptions(true) {
		if err := option(&options); err != nil {
			t.Fatal(err)
		}
	}
	if options.TLSConfig == nil || options.TLSConfig.MinVersion != tls.VersionTLS13 {
		t.Fatalf("NATS TLS settings = %#v, want TLS 1.3 only", options.TLSConfig)
	}
	want := []tls.CurveID{tls.X25519MLKEM768, tls.X25519}
	if !slices.Equal(options.TLSConfig.CurvePreferences, want) {
		t.Fatalf("NATS curves = %v, want %v", options.TLSConfig.CurvePreferences, want)
	}
	if len(natsTLSOptions(false)) != 0 {
		t.Fatal("a plaintext NATS URL must not be forced into TLS")
	}
}

func TestRefuseUnaskedTLSRefusesAPlaintextURLToATLSServer(t *testing.T) {
	if err := refuseUnaskedTLS(false, true); !errors.Is(err, ErrNATSNeedsTLSURL) {
		t.Fatalf("plaintext URL to a TLS server: err = %v, want ErrNATSNeedsTLSURL", err)
	}
	for _, asked := range []bool{true, false} {
		if err := refuseUnaskedTLS(asked, asked); err != nil {
			t.Fatalf("refuseUnaskedTLS(%v, %v) = %v, want nil", asked, asked, err)
		}
	}
}

func TestConnectNATSRefusesATLS12OnlyServer(t *testing.T) {
	legacy := tlspolicytest.LegacyServer(t, &tls.Config{MaxVersion: tls.VersionTLS12})
	server := startNATSServer(t, &natsserver.Options{Host: "127.0.0.1", Port: -1, TLS: true, TLSConfig: legacy.TLS.Clone()})
	_, address, _ := strings.Cut(server.ClientURL(), "://")
	_, err := ConnectNATS("tls://" + address)
	tlspolicytest.RequireProtocolRefusal(t, err)
}

func TestConnectNATSKeepsAPlaintextServerInPlaintext(t *testing.T) {
	server := startNATSServer(t, &natsserver.Options{Host: "127.0.0.1", Port: -1})
	conn, err := ConnectNATS(server.ClientURL())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if conn.TLSRequired() {
		t.Fatal("a plaintext server must stay in plaintext")
	}
}

func startNATSServer(t *testing.T, options *natsserver.Options) *natsserver.Server {
	t.Helper()
	server, err := natsserver.NewServer(options)
	if err != nil {
		t.Fatal(err)
	}
	go server.Start()
	t.Cleanup(server.Shutdown)
	if !server.ReadyForConnections(5 * time.Second) {
		t.Fatal("NATS server not ready")
	}
	return server
}
