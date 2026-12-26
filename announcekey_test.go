package main

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"strings"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	transport "github.com/Herrscherd/herrscher-transport"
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
	if _, err := newResolver(testMessages(), slog.New(slog.DiscardHandler), ""); !errors.Is(err, errAnnounceKeyUnset) {
		t.Fatalf("remote without key = %v, want errAnnounceKeyUnset", err)
	}
}

func TestNewResolverNeedsNoAnnounceKeyWhenLocal(t *testing.T) {
	t.Setenv("HERRSCHER_REMOTE", "")
	t.Setenv("HERRSCHER_TLS_CA", "")
	t.Setenv("HERRSCHER_TLS_CERT", "")
	t.Setenv("HERRSCHER_TLS_KEY", "")
	if _, err := newResolver(testMessages(), slog.New(slog.DiscardHandler), ""); err != nil {
		t.Fatalf("local resolver = %v, want nil", err)
	}
}

func TestNewResolverRefusesAWeakAnnounceKeyWhenRemote(t *testing.T) {
	t.Setenv("HERRSCHER_REMOTE", "memory")
	t.Setenv("HERRSCHER_TLS_CA", "")
	t.Setenv("HERRSCHER_TLS_CERT", "")
	t.Setenv("HERRSCHER_TLS_KEY", "")
	if _, err := newResolver(testMessages(), slog.New(slog.DiscardHandler), weakAnnounceKey); !errors.Is(err, transport.ErrWeakAnnounceKey) {
		t.Fatalf("remote with a weak key = %v, want transport.ErrWeakAnnounceKey", err)
	}
}

func TestOnlyTheMemoryIsAcceptedAsARemoteCategory(t *testing.T) {
	cases := map[string]struct {
		remote  bool
		refused bool
	}{
		"":               {},
		"  ":             {},
		"memory":         {remote: true},
		"backend":        {refused: true},
		"memory,backend": {refused: true},
	}
	for value, want := range cases {
		t.Run(value, func(t *testing.T) {
			t.Setenv("HERRSCHER_REMOTE", value)
			remote, err := memoryIsRemote(testMessages(), i18n.English)
			if remote != want.remote || errors.Is(err, errRemoteUnsupported) != want.refused {
				t.Fatalf("HERRSCHER_REMOTE=%q: remote = %v, err = %v, want %+v", value, remote, err, want)
			}
		})
	}
}

func TestNewResolverRefusesARemoteCategoryOtherThanTheMemory(t *testing.T) {
	t.Setenv("HERRSCHER_REMOTE", "orchestrator")
	if _, err := newResolver(testMessages(), slog.New(slog.DiscardHandler), longAnnounceKey); !errors.Is(err, errRemoteUnsupported) {
		t.Fatalf("resolver of a remote orchestrator = %v, want errRemoteUnsupported", err)
	}
}

func TestTheResolverLooksForTheMemoryInstanceOfTheEnvironment(t *testing.T) {
	t.Setenv("HERRSCHER_REMOTE", "memory")
	t.Setenv("HERRSCHER_NATS", startBroker(t))
	t.Setenv("HERRSCHER_MEMORY_INSTANCE", " memory-far ")
	registerHostedMemory(t)
	resolver, err := newResolver(testMessages(), slog.New(slog.DiscardHandler), longAnnounceKey)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 200*time.Millisecond)
	defer cancel()
	_, _, err = resolver.Memory(ctx, contracts.Default.Memories(), os.Getenv)
	if err == nil || !strings.Contains(err.Error(), "the memory memory-far,") {
		t.Fatalf("resolve = %v, want an error that names memory-far", err)
	}
}
