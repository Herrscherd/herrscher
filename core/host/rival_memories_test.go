package host

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	transport "github.com/Herrscherd/herrscher-transport"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/obs"
)

const (
	quickSettle   = 400 * time.Millisecond
	localInstance = "memory-0"
	farInstance   = "memory-far"
)

func quickResolver(t *testing.T, natsURL string) *Resolver {
	t.Helper()
	resolver := newResolver(clitext.NewMessages(), true, natsURL)
	resolver.SetAnnounceKey(testAnnounceKey(t))
	resolver.SetLogger(slog.New(slog.DiscardHandler))
	resolver.settle = quickSettle
	return resolver
}

func vaultHolding(key string) *fakeMemory {
	return &fakeMemory{nodes: map[string]contracts.Node{key: {Key: key, Kind: contracts.KindSkill}}}
}

func announcedAt(instance, addr string) transport.Announcement {
	return transport.Announcement{InstanceID: instance, GrpcAddr: addr, Kind: "sqlite", Category: contracts.CategoryMemory}
}

func watchHearing(announcements ...transport.Announcement) *remoteWatch {
	watch := newRemoteWatch("", func(string) bool { return true }, func(error) {})
	for _, announcement := range announcements {
		watch.record(announcement)
	}
	return watch
}

func TestTwoAnnouncedMemoriesAreRefused(t *testing.T) {
	for name, second := range map[string]string{"under two names": farInstance, "under one name": localInstance} {
		t.Run(name, func(t *testing.T) {
			natsURL := startNATS(t)
			t.Cleanup(announceMemoryAs(t, natsURL, localInstance, vaultHolding("skill/local")))
			t.Cleanup(announceMemoryAs(t, natsURL, second, vaultHolding("skill/far")))
			resolver := quickResolver(t, natsURL)
			var dials int
			resolver.dialMemory = func(ctx context.Context) (contracts.Memory, error) {
				dials++
				return resolver.dialRemoteMemoryOnce(ctx)
			}
			mem, _, err := resolver.Memory(t.Context(), remotePlugin(), func(string) string { return "" })
			if err == nil {
				read := firstKey(t.Context(), t, mem)
				obs.LogCleanup(mem.Close())
				t.Fatalf("resolved %q without a word on the other memory", read)
			}
			if !errors.Is(err, errRivalMemories) || dials != 1 {
				t.Fatalf("refused with %v after %d attempt(s), want the two memories named at once", err, dials)
			}
			for lang, want := range map[i18n.Language]string{i18n.English: "two memories announce themselves", i18n.French: "deux mémoires s'annoncent"} {
				told := LocalizeError(clitext.NewMessages(), lang, err).Error()
				for _, part := range []string{want, localInstance, second, "HERRSCHER_MEMORY_INSTANCE"} {
					if !strings.Contains(told, part) {
						t.Errorf("told %q in %v, want it to name %q", told, lang, part)
					}
				}
			}
		})
	}
}

func TestARelaunchedPluginHostIsOneMemory(t *testing.T) {
	const before, after = "127.0.0.1:7000", "127.0.0.1:7001"
	cases := map[string]struct {
		heard []transport.Announcement
		want  string
	}{
		"announced again":             {[]transport.Announcement{announcedAt(localInstance, before), announcedAt(localInstance, before)}, before},
		"relaunched at a new port":    {[]transport.Announcement{announcedAt(localInstance, before), announcedAt(localInstance, after), announcedAt(localInstance, after)}, after},
		"relaunched under a new name": {[]transport.Announcement{announcedAt(localInstance, before), announcedAt(farInstance, after), announcedAt(farInstance, after)}, after},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			announced, err := quickResolver(t, "").awaitMemory(t.Context(), watchHearing(tc.heard...))
			if err != nil || announced.GrpcAddr != tc.want {
				t.Fatalf("awaitMemory = %v, %v, want the memory at %s", announced, err, tc.want)
			}
		})
	}
}

func TestTheNamedPluginHostIsTheOnlyMemory(t *testing.T) {
	natsURL := startNATS(t)
	t.Cleanup(announceMemoryAs(t, natsURL, localInstance, vaultHolding("skill/local")))
	t.Cleanup(announceMemoryAs(t, natsURL, farInstance, vaultHolding("skill/far")))
	resolver := quickResolver(t, natsURL)
	resolver.SetMemoryInstance(farInstance)
	mem, _, err := resolver.Memory(t.Context(), remotePlugin(), func(string) string { return "" })
	if err != nil {
		t.Fatal(err)
	}
	defer func() { obs.LogCleanup(mem.Close()) }()
	if got := firstKey(t.Context(), t, mem); got != "skill/far" {
		t.Fatalf("read %q, want the vault of the named plugin-host", got)
	}
}

func TestAnAbsentNamedPluginHostIsToldByItsName(t *testing.T) {
	resolver := quickResolver(t, "")
	resolver.SetMemoryInstance(farInstance)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, err := resolver.awaitMemory(ctx, watchHearing())
	for lang, want := range map[i18n.Language]string{i18n.English: "has not announced itself", i18n.French: "n'a pas annoncé son adresse"} {
		told := LocalizeError(clitext.NewMessages(), lang, err).Error()
		if !strings.Contains(told, want) || !strings.Contains(told, farInstance) {
			t.Errorf("told %q in %v, want it to say %q of %s", told, lang, want, farInstance)
		}
	}
}

func TestTheDaemonStartsAPluginHostUnlessAnotherOneIsNamed(t *testing.T) {
	remote := unreachableRemoteMemory(errors.New("unused"))
	cases := map[string]struct {
		options Options
		want    bool
	}{
		"local memory":        {Options{}, false},
		"remote by default":   {Options{RemoteMemory: remote}, true},
		"named plugin-host":   {Options{RemoteMemory: remote, MemoryInstance: farInstance}, false},
		"name without remote": {Options{MemoryInstance: farInstance}, false},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			if got := tc.options.startsPluginHost(); got != tc.want {
				t.Fatalf("startsPluginHost = %v, want %v", got, tc.want)
			}
		})
	}
}
