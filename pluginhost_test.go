package main

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"flag"
	"io"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	natsserver "github.com/nats-io/nats-server/v2/server"
	"github.com/nats-io/nats.go"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/status"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher-contracts/memory"
	"github.com/Herrscherd/herrscher-contracts/plugin"
	transport "github.com/Herrscherd/herrscher-transport"
	"github.com/Herrscherd/herrscher/core/errortext"
)

func TestRunPluginHostFailsClosedOnHalfTLS(t *testing.T) {
	cases := []struct {
		name          string
		ca, cert, key string
	}{
		{"key only", "", "", "/k.pem"},
		{"cert only", "", "/c.pem", ""},
		{"ca only", "/a.pem", "", ""},
		{"cert+key, no ca", "", "/c.pem", "/k.pem"},
		{"ca+key, no cert", "/a.pem", "", "/k.pem"},
		{"ca+cert, no key", "/a.pem", "/c.pem", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("HERRSCHER_TLS_CA", tc.ca)
			t.Setenv("HERRSCHER_TLS_CERT", tc.cert)
			t.Setenv("HERRSCHER_TLS_KEY", tc.key)
			t.Setenv("HERRSCHER_STATE_DIR", t.TempDir())
			t.Setenv("LANG", "en_US.UTF-8")
			err := runPluginHost(context.Background(), testMessages(), nil)
			if err == nil || !strings.HasPrefix(err.Error(), "plugin-host") || !strings.Contains(err.Error(), "TLS is half-configured") {
				t.Fatalf("want a fail-closed TLS error, got %v", err)
			}
		})
	}
}

func TestRunPluginHostLocalizesHalfTLSInFrench(t *testing.T) {
	t.Setenv("HERRSCHER_TLS_CA", "")
	t.Setenv("HERRSCHER_TLS_CERT", "")
	t.Setenv("HERRSCHER_TLS_KEY", "/k.pem")
	t.Setenv("HERRSCHER_STATE_DIR", t.TempDir())
	t.Setenv("LANG", "fr_FR.UTF-8")
	err := runPluginHost(context.Background(), testMessages(), nil)
	if err == nil || !strings.HasPrefix(err.Error(), "plugin-host") || !strings.Contains(err.Error(), "configuré à moitié") || strings.Contains(err.Error(), "half-configured") {
		t.Fatalf("want the French partial TLS error, got %v", err)
	}
}

func TestThePluginServerTellsAnUnusableTLSSetupInTheLanguageOfTheOperator(t *testing.T) {
	_, err := newPluginServer(testMessages(), i18n.French, transport.TLSConfig{KeyFile: "/k.pem"})
	if err == nil {
		t.Fatal("a half-configured TLS started a server")
	}
	if text := errortext.Localize(testMessages(), i18n.French, err).Error(); strings.Count(text, "configuré à moitié") != 1 || strings.Contains(text, "half-configured") {
		t.Fatalf("text = %q, want the French partial TLS error once", text)
	}
}

func TestPluginHostReadsTheNATSURLFromTheEnvironmentByDefault(t *testing.T) {
	const url = "tls://operator:hunter2@nats.example:4222"
	t.Setenv("HERRSCHER_NATS", url)
	if got := pluginHostNATSURL(""); got != url {
		t.Fatalf("pluginHostNATSURL(\"\") = %q, want %q", got, url)
	}
	if got := pluginHostNATSURL("tls://other:4222"); got != "tls://other:4222" {
		t.Fatalf("pluginHostNATSURL with --nats = %q, want the flag", got)
	}
	t.Setenv("HERRSCHER_NATS", "")
	if got := pluginHostNATSURL(""); got != nats.DefaultURL {
		t.Fatalf("pluginHostNATSURL without HERRSCHER_NATS = %q, want %q", got, nats.DefaultURL)
	}
}

func TestPluginHostHelpNeverShowsTheNATSURL(t *testing.T) {
	t.Setenv("HERRSCHER_NATS", "tls://operator:hunter2@nats.example:4222")
	var out strings.Builder
	stderr := os.Stderr
	read, write, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		os.Stderr = stderr
		if err := read.Close(); err != nil {
			t.Error(err)
		}
	})
	os.Stderr = write
	helpErr := runPluginHost(context.Background(), testMessages(), []string{"-h"})
	os.Stderr = stderr
	if !errors.Is(helpErr, flag.ErrHelp) {
		t.Fatalf("plugin-host -h err = %v, want flag.ErrHelp", helpErr)
	}
	if err := write.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := io.Copy(&out, read); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out.String(), "hunter2") {
		t.Fatalf("plugin-host help shows the NATS password:\n%s", out.String())
	}
}

func TestPluginHostAnnouncesTheCapabilitiesOfTheMemoryItServes(t *testing.T) {
	got := startHostedMemory(t, transport.TLSConfig{})
	want := transport.Announcement{
		Kind:       "fake",
		Category:   contracts.CategoryMemory,
		GrpcAddr:   got.GrpcAddr,
		InstanceID: "memory-0",
		Memory:     transport.MemoryCapabilities{Provisioner: true, Deleter: true},
	}
	if got != want {
		t.Errorf("announcement = %+v, want %+v", got, want)
	}
}

func TestAHostedMemoryRefusesAClientWithoutACertificateOfItsCA(t *testing.T) {
	served := selfSignedTLS(t)
	stranger := selfSignedTLS(t)
	stranger.CAFile = served.CAFile
	announced := startHostedMemory(t, served)

	if err := recordOver(t, announced, clientCredentials(t, served)); err != nil {
		t.Fatalf("a client of the same CA = %v, want its note recorded", err)
	}
	cases := []struct {
		name  string
		creds credentials.TransportCredentials
	}{
		{"no certificate", credentials.NewTLS(&tls.Config{RootCAs: rootsOf(t, served.CAFile), MinVersion: tls.VersionTLS13})},
		{"certificate of another CA", clientCredentials(t, stranger)},
		{"plaintext", nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if err := recordOver(t, announced, tc.creds); status.Code(err) != codes.Unavailable {
				t.Fatalf("Record = %v, want the connection refused", err)
			}
		})
	}
}

func startHostedMemory(t *testing.T, tlsCfg transport.TLSConfig) transport.Announcement {
	t.Helper()
	registerHostedMemory(t)
	t.Setenv("HERRSCHER_BIND", "")
	key, err := announceKeyFromSecret(longAnnounceKey, testMessages())
	if err != nil {
		t.Fatal(err)
	}
	broker := startBroker(t)
	announced := watchAnnouncements(t, broker, key)
	ctx, stop := context.WithCancel(t.Context())
	served := make(chan error, 1)
	go func() {
		served <- hostMemory(ctx, testMessages(), i18n.English, memoryService{
			instanceID:  "memory-0",
			natsURL:     broker,
			announceKey: key,
			tls:         tlsCfg,
		})
	}()
	select {
	case ann := <-announced:
		t.Cleanup(func() {
			stop()
			if err := <-served; err != nil {
				t.Errorf("plugin-host = %v, want a clean stop", err)
			}
		})
		return ann
	case err := <-served:
		stop()
		t.Fatalf("plugin-host stopped before announcing: %v", err)
	case <-time.After(10 * time.Second):
		stop()
		t.Fatal("plugin-host announced nothing")
	}
	return transport.Announcement{}
}

func recordOver(t *testing.T, announced transport.Announcement, creds credentials.TransportCredentials) error {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	mem, err := transport.DialMemory(ctx, announced, creds)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if closeErr := mem.Close(); closeErr != nil {
			t.Error(closeErr)
		}
	}()
	return mem.Record(ctx, memory.Node{Key: "facts/x", Title: "X"})
}

func clientCredentials(t *testing.T, tlsCfg transport.TLSConfig) credentials.TransportCredentials {
	t.Helper()
	creds, err := tlsCfg.ClientCredentials()
	if err != nil {
		t.Fatal(err)
	}
	return creds
}

func rootsOf(t *testing.T, caFile string) *x509.CertPool {
	t.Helper()
	pemBytes, err := os.ReadFile(caFile)
	if err != nil {
		t.Fatal(err)
	}
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM(pemBytes) {
		t.Fatal("the CA file holds no certificate")
	}
	return roots
}

func selfSignedTLS(t *testing.T) transport.TLSConfig {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		NotBefore:             time.Unix(0, 0),
		NotAfter:              time.Unix(1<<31, 0),
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageDigitalSignature,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth, x509.ExtKeyUsageClientAuth},
		BasicConstraintsValid: true,
		IsCA:                  true,
		IPAddresses:           []net.IP{net.IPv4(127, 0, 0, 1)},
	}
	certDER, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	keyDER, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	certFile := writePEMFile(t, "cert.pem", "CERTIFICATE", certDER)
	return transport.TLSConfig{CAFile: certFile, CertFile: certFile, KeyFile: writePEMFile(t, "key.pem", "PRIVATE KEY", keyDER)}
}

func writePEMFile(t *testing.T, name, blockType string, der []byte) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, pem.EncodeToMemory(&pem.Block{Type: blockType, Bytes: der}), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

type hostedMemory struct {
	memory.Memory
	memory.Provisioner
	memory.Deleter
}

func (hostedMemory) Record(context.Context, memory.Node) error { return nil }
func (hostedMemory) Close() error                              { return nil }

func registerHostedMemory(t *testing.T) {
	t.Helper()
	saved := plugin.Default
	t.Cleanup(func() { plugin.Default = saved })
	plugin.Default = hostedMemoryRegistry()
}

func hostedMemoryRegistry() plugin.Registry {
	registry := plugin.Registry{}
	registry.Register(plugin.Plugin{
		Manifest: contracts.Manifest{Kind: "fake", Category: contracts.CategoryMemory},
		Memory: func(context.Context, contracts.PluginConfig) (memory.Memory, error) {
			return hostedMemory{}, nil
		},
	})
	return registry
}

func startBroker(t *testing.T) string {
	t.Helper()
	broker, err := natsserver.NewServer(&natsserver.Options{Host: "127.0.0.1", Port: -1})
	if err != nil {
		t.Fatal(err)
	}
	go broker.Start()
	t.Cleanup(broker.Shutdown)
	if !broker.ReadyForConnections(5 * time.Second) {
		t.Fatal("the NATS server is not ready")
	}
	return broker.ClientURL()
}

func watchAnnouncements(t *testing.T, broker string, key transport.AnnounceKey) <-chan transport.Announcement {
	t.Helper()
	conn, err := nats.Connect(broker)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(conn.Close)
	announced := make(chan transport.Announcement, 1)
	keepFirst := func(ann transport.Announcement) {
		select {
		case announced <- ann:
		default:
		}
	}
	rejected := func(err error) { t.Errorf("announcement rejected: %v", err) }
	if _, err := transport.WatchAnnouncements(conn, key, keepFirst, rejected); err != nil {
		t.Fatal(err)
	}
	if err := conn.Flush(); err != nil {
		t.Fatal(err)
	}
	return announced
}

func TestAPluginHostStoppedBeforeItServesStopsCleanly(t *testing.T) {
	listener, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	server := grpc.NewServer()
	server.GracefulStop()
	if err := serveUntilDone(t.Context(), server, listener); err != nil {
		t.Fatalf("serveUntilDone = %v, want a clean stop", err)
	}
}
