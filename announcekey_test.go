package main

import (
	"errors"
	"log/slog"
	"testing"

	transport "github.com/Herrscherd/herrscher-transport"
	"github.com/Herrscherd/herrscher/core/clitext"
)

const (
	weakAnnounceKey = "too-short"
	longAnnounceKey = "0123456789abcdef0123456789abcdef"
)

func TestAnnounceKeyFromSecretRefusesUnset(t *testing.T) {
	if _, err := announceKeyFromSecret("", testMessages()); !errors.Is(err, errAnnounceKeyUnset) {
		t.Fatalf("unset key = %v, want errAnnounceKeyUnset", err)
	}
}

func TestAnnounceKeyFromSecretRefusesShortSecret(t *testing.T) {
	if _, err := announceKeyFromSecret(weakAnnounceKey, testMessages()); !errors.Is(err, transport.ErrWeakAnnounceKey) {
		t.Fatalf("short key = %v, want transport.ErrWeakAnnounceKey", err)
	}
}

func TestAnnounceKeyFromSecretAcceptsLongSecret(t *testing.T) {
	if _, err := announceKeyFromSecret(longAnnounceKey, testMessages()); err != nil {
		t.Fatalf("valid key = %v, want nil", err)
	}
}

func TestNewResolverRequiresAnnounceKeyWhenRemote(t *testing.T) {
	t.Setenv("HERRSCHER_REMOTE", "memory")
	t.Setenv("HERRSCHER_TLS_CA", "")
	t.Setenv("HERRSCHER_TLS_CERT", "")
	t.Setenv("HERRSCHER_TLS_KEY", "")
	if _, err := newResolver(testMessages(), clitext.NewMessages(), slog.New(slog.DiscardHandler), ""); !errors.Is(err, errAnnounceKeyUnset) {
		t.Fatalf("remote without key = %v, want errAnnounceKeyUnset", err)
	}
}

func TestNewResolverNeedsNoAnnounceKeyWhenLocal(t *testing.T) {
	t.Setenv("HERRSCHER_REMOTE", "")
	t.Setenv("HERRSCHER_TLS_CA", "")
	t.Setenv("HERRSCHER_TLS_CERT", "")
	t.Setenv("HERRSCHER_TLS_KEY", "")
	if _, err := newResolver(testMessages(), clitext.NewMessages(), slog.New(slog.DiscardHandler), ""); err != nil {
		t.Fatalf("local resolver = %v, want nil", err)
	}
}

func TestNewResolverRefusesAWeakAnnounceKeyWhenRemote(t *testing.T) {
	t.Setenv("HERRSCHER_REMOTE", "memory")
	t.Setenv("HERRSCHER_TLS_CA", "")
	t.Setenv("HERRSCHER_TLS_CERT", "")
	t.Setenv("HERRSCHER_TLS_KEY", "")
	if _, err := newResolver(testMessages(), clitext.NewMessages(), slog.New(slog.DiscardHandler), weakAnnounceKey); !errors.Is(err, transport.ErrWeakAnnounceKey) {
		t.Fatalf("remote with a weak key = %v, want transport.ErrWeakAnnounceKey", err)
	}
}
