package memorylink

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

func TestNATSURLsAsksForTLSOnlyForATLSScheme(t *testing.T) {
	cases := map[string]bool{
		"nats://127.0.0.1:4222":                       false,
		"127.0.0.1:4222":                              false,
		"localhost:4222":                              false,
		"localhost.:4222":                             false,
		"LOCALHOST:4222":                              false,
		"nats://[::1]:4222":                           false,
		"ws://127.0.0.1:8080":                         false,
		"tls://nats.example:4222":                     true,
		"TLS://nats.example:4222":                     true,
		"wss://nats.example:443":                      true,
		"nats://127.0.0.1:4222, tls://b.example:4222": true,
	}
	for urls, want := range cases {
		got, err := natsURLsAsksForTLS(urls)
		if err != nil || got != want {
			t.Errorf("natsURLsAsksForTLS(%q) = %v, %v, want %v, nil", urls, got, err, want)
		}
	}
}

func TestConnectNATSRefusesAPlaintextURLOffThisMachine(t *testing.T) {
	for _, urls := range []string{
		"nats://user:pass@192.0.2.1:4222",
		"192.0.2.1:4222",
		"ws://nats.example:8080",
		"nats://localhost.example:4222",
		"nats://127.1:4222",
		"nats://127.0.0.1.:4222",
		"tls://nats.example:4222, nats://192.0.2.1:4222",
	} {
		if _, err := ConnectNATS(urls); !errors.Is(err, ErrNATSNeedsTLSURL) {
			t.Errorf("ConnectNATS(%q) err = %v, want ErrNATSNeedsTLSURL", urls, err)
		}
	}
}

func TestConnectNATSRefusesAnEntryThatNamesNoServer(t *testing.T) {
	for _, urls := range []string{
		"",
		"nats://",
		"nats://:4222",
		"nats://127.0.0.1:4222,",
		"nats://127.0.0.1:4222, ,tls://b.example:4222",
		"nats://user:pa%zzss@127.0.0.1:4222",
	} {
		_, err := ConnectNATS(urls)
		if !errors.Is(err, ErrNATSURLNamesNoServer) {
			t.Errorf("ConnectNATS(%q) err = %v, want ErrNATSURLNamesNoServer", urls, err)
		}
		if err != nil && strings.Contains(err.Error(), "pa%zzss") {
			t.Errorf("ConnectNATS(%q) err = %v, the password reached the error text", urls, err)
		}
	}
}

func TestNATSOptionsApplyTheThirdPartyPolicyAndIgnoreDiscoveredServers(t *testing.T) {
	options := nats.GetDefaultOptions()
	for _, option := range natsOptions(true) {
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
	if !options.IgnoreDiscoveredServers {
		t.Fatal("servers announced by the cluster must be ignored")
	}
	if options.MaxReconnect >= 0 {
		t.Fatalf("a dropped connection is given up after %d tries, want it opened again however long the outage", options.MaxReconnect)
	}
	plain := nats.GetDefaultOptions()
	for _, option := range natsOptions(false) {
		if err := option(&plain); err != nil {
			t.Fatal(err)
		}
	}
	if plain.TLSConfig != nil || !plain.IgnoreDiscoveredServers {
		t.Fatalf("plaintext NATS options = TLS %#v, ignore discovered %v", plain.TLSConfig, plain.IgnoreDiscoveredServers)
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
