package main

import (
	"context"
	"strings"
	"testing"

	"github.com/nats-io/nats.go"

	"github.com/Herrscherd/herrscher/core/host"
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
			err := runPluginHost(context.Background(), testMessages(), host.NewMessages(), []string{"--category", "memory"})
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
	err := runPluginHost(context.Background(), testMessages(), host.NewMessages(), []string{"--category", "memory"})
	if err == nil || !strings.HasPrefix(err.Error(), "plugin-host") || !strings.Contains(err.Error(), "configuré à moitié") || strings.Contains(err.Error(), "half-configured") {
		t.Fatalf("want the French partial TLS error, got %v", err)
	}
}

func TestPluginHostReadsTheNATSURLFromTheEnvironmentByDefault(t *testing.T) {
	const url = "tls://operator:hunter2@nats.example:4222"
	t.Setenv("HERRSCHER_NATS", url)
	if got := pluginHostDefaultNATSURL(); got != url {
		t.Fatalf("pluginHostDefaultNATSURL() = %q, want %q", got, url)
	}
	t.Setenv("HERRSCHER_NATS", "")
	if got := pluginHostDefaultNATSURL(); got != nats.DefaultURL {
		t.Fatalf("pluginHostDefaultNATSURL() without HERRSCHER_NATS = %q, want %q", got, nats.DefaultURL)
	}
}
