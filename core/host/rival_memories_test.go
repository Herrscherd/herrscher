package host

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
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

type beat struct {
	at           time.Duration
	announcement transport.Announcement
}

func awaitHearing(t *testing.T, beats []beat) (transport.Announcement, error) {
	t.Helper()
	var (
		announced transport.Announcement
		err       error
	)
	synctest.Test(t, func(t *testing.T) {
		resolver := quickResolver(t, "")
		resolver.settle = AnnounceInterval + announceMargin
		watch := newRemoteWatch("", func(string) bool { return true }, func(error) {})
		var speaking sync.WaitGroup
		speaking.Go(func() {
			started := time.Now()
			for _, next := range beats {
				time.Sleep(next.at - time.Since(started))
				watch.record(next.announcement)
			}
		})
		announced, err = resolver.awaitMemory(t.Context(), watch)
		speaking.Wait()
	})
	return announced, err
}

func assertToldInBothLanguages(t *testing.T, refusal error, instances ...string) {
	t.Helper()
	for lang, want := range map[i18n.Language]string{i18n.English: "two memories announce themselves", i18n.French: "deux mémoires s'annoncent"} {
		told := LocalizeError(clitext.NewMessages(), lang, refusal).Error()
		for _, part := range append([]string{want, "HERRSCHER_MEMORY_INSTANCE"}, instances...) {
			if !strings.Contains(told, part) {
				t.Errorf("told %q in %v, want it to name %q", told, lang, part)
			}
		}
	}
}

func TestTwoAnnouncedMemoriesAreRefused(t *testing.T) {
	for name, second := range map[string]string{"under two names": farInstance, "under one name": localInstance} {
		t.Run(name, func(t *testing.T) {
			natsURL := startNATS(t)
			t.Cleanup(announceMemoryAs(t, natsURL, localInstance, vaultHolding("skill/local")))
			t.Cleanup(announceMemoryAs(t, natsURL, second, vaultHolding("skill/far")))
			resolver := quickResolver(t, natsURL)
			resolver.settle = AnnounceInterval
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
			assertToldInBothLanguages(t, err, localInstance, second)
		})
	}
}

func TestTheLogNamesTheTwoMemoriesRefused(t *testing.T) {
	resolver := quickResolver(t, "")
	var logged bytes.Buffer
	resolver.SetLogger(obs.NewLogger(&logged, slog.LevelInfo))
	resolver.dialMemory = func(context.Context) (contracts.Memory, error) {
		return nil, resolver.rivalMemories(rivals{first: announcer{instance: localInstance}, second: announcer{instance: farInstance}})
	}
	if _, _, err := resolver.Memory(t.Context(), remotePlugin(), func(string) string { return "" }); !errors.Is(err, errRivalMemories) {
		t.Fatalf("Memory = %v, want the two memories refused", err)
	}
	for _, part := range []string{"level=WARN", localInstance, farInstance} {
		if !strings.Contains(logged.String(), part) {
			t.Errorf("logged %q, want %q in it", logged.String(), part)
		}
	}
}

func TestTwoLivingMemoriesAreRefusedWhateverTheirBeats(t *testing.T) {
	one, other := announcedAt(localInstance, "127.0.0.1:7000"), announcedAt(farInstance, "127.0.0.1:7001")
	for name, beats := range map[string][]beat{
		"half a beat apart":         {{300 * time.Millisecond, one}, {1300 * time.Millisecond, other}, {2300 * time.Millisecond, one}, {3300 * time.Millisecond, other}, {4300 * time.Millisecond, one}},
		"nearly together":           {{300 * time.Millisecond, one}, {350 * time.Millisecond, other}, {2300 * time.Millisecond, one}, {2350 * time.Millisecond, other}},
		"one just before the other": {{300 * time.Millisecond, one}, {2 * time.Second, other}, {2300 * time.Millisecond, one}, {4 * time.Second, other}, {4300 * time.Millisecond, one}},
		"one beat delayed":          {{300 * time.Millisecond, one}, {1300 * time.Millisecond, other}, {2900 * time.Millisecond, one}, {3300 * time.Millisecond, other}, {4300 * time.Millisecond, one}},
		"the second starts later":   {{300 * time.Millisecond, one}, {2300 * time.Millisecond, one}, {2500 * time.Millisecond, other}, {4300 * time.Millisecond, one}, {4500 * time.Millisecond, other}},
	} {
		t.Run(name, func(t *testing.T) {
			if announced, err := awaitHearing(t, beats); !errors.Is(err, errRivalMemories) {
				t.Fatalf("awaitMemory = %v, %v, want the two memories refused", announced, err)
			}
		})
	}
}

func TestARelaunchedPluginHostIsOneMemory(t *testing.T) {
	const before, after = "127.0.0.1:7000", "127.0.0.1:7001"
	old, moved, renamed := announcedAt(localInstance, before), announcedAt(localInstance, after), announcedAt(farInstance, after)
	cases := map[string]struct {
		heard []beat
		want  string
	}{
		"announced again":             {[]beat{{300 * time.Millisecond, old}, {2300 * time.Millisecond, old}}, before},
		"relaunched at a new port":    {[]beat{{300 * time.Millisecond, old}, {1200 * time.Millisecond, moved}, {3200 * time.Millisecond, moved}}, after},
		"relaunched under a new name": {[]beat{{300 * time.Millisecond, old}, {1200 * time.Millisecond, renamed}, {3200 * time.Millisecond, renamed}}, after},
		"last words heard late":       {[]beat{{300 * time.Millisecond, old}, {time.Second, moved}, {1600 * time.Millisecond, old}, {3 * time.Second, moved}, {5 * time.Second, moved}}, after},
		"only the last words heard":   {[]beat{{250 * time.Millisecond, moved}, {600 * time.Millisecond, old}, {2250 * time.Millisecond, moved}, {4250 * time.Millisecond, moved}}, after},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			announced, err := awaitHearing(t, tc.heard)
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
	_, err := resolver.awaitMemory(ctx, newRemoteWatch(farInstance, func(string) bool { return true }, func(error) {}))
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
