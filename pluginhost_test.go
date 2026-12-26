package main

import (
	"context"
	"errors"
	"flag"
	"io"
	"os"
	"strings"
	"testing"
	"time"

	natsserver "github.com/nats-io/nats-server/v2/server"
	"github.com/nats-io/nats.go"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	transport "github.com/Herrscherd/herrscher-transport"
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
			err := runPluginHost(context.Background(), testMessages(), []string{"--category", "memory"})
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
	err := runPluginHost(context.Background(), testMessages(), []string{"--category", "memory"})
	if err == nil || !strings.HasPrefix(err.Error(), "plugin-host") || !strings.Contains(err.Error(), "configuré à moitié") || strings.Contains(err.Error(), "half-configured") {
		t.Fatalf("want the French partial TLS error, got %v", err)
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
		served <- servePlugin(ctx, testMessages(), i18n.English, pluginService{
			category:    contracts.CategoryMemory,
			instanceID:  "memory-0",
			natsURL:     broker,
			announceKey: key,
		})
	}()
	select {
	case got := <-announced:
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
	case err := <-served:
		t.Fatalf("plugin-host stopped before announcing: %v", err)
	case <-time.After(10 * time.Second):
		t.Fatal("plugin-host announced nothing")
	}
	stop()
	if err := <-served; err != nil {
		t.Fatalf("plugin-host = %v, want a clean stop", err)
	}
}

type hostedMemory struct {
	contracts.Memory
	contracts.Provisioner
	contracts.Deleter
}

func (hostedMemory) Record(context.Context, contracts.Node) error { return nil }
func (hostedMemory) Close() error                                 { return nil }

func registerHostedMemory(t *testing.T) {
	t.Helper()
	saved := contracts.Default
	t.Cleanup(func() { contracts.Default = saved })
	contracts.Default = contracts.Registry{}
	contracts.Default.Register(contracts.Plugin{
		Manifest: contracts.Manifest{Kind: "fake", Category: contracts.CategoryMemory},
		Memory: func(context.Context, contracts.PluginConfig) (contracts.Memory, error) {
			return hostedMemory{}, nil
		},
	})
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
