package host

import (
	"context"
	"errors"
	"maps"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	corehealth "github.com/Herrscherd/herrscher/core/health"
	"github.com/Herrscherd/herrscher/core/internal/session/compaction"
	"github.com/Herrscherd/herrscher/core/localized"
)

func assertReason(t *testing.T, got corehealth.RemoteMemory, want corehealth.Reason) {
	t.Helper()
	if got.Reason == nil || got.Reason.Key != want.Key || got.Reason.Cause != want.Cause || !maps.Equal(got.Reason.Params, want.Params) {
		t.Fatalf("remote memory = %+v with reason %+v, want the reason %+v", got, got.Reason, want)
	}
}

func TestHealthNamesTheServingMemoryOverTheConnectionTheDaemonKeeps(t *testing.T) {
	for name, named := range map[string]string{"any instance": "", "named instance": localInstance} {
		t.Run(name, func(t *testing.T) {
			opened := registerLocalMemoryTrap(t)
			natsURL, _ := startRemoteMemory(t, remoteVault())
			remote := countedRemoteMemory(t, natsURL)
			resolver, err := remote.resolver()
			if err != nil {
				t.Fatal(err)
			}
			resolver.SetMemoryInstance(named)
			needs := Options{RemoteMemory: remote.RemoteMemory}.healthNeeds(healthSources{messages: clitext.NewMessages(), compaction: &compaction.Policy{}})
			first := needs.RemoteMemory(t.Context())
			borrowOnce(t, remote)
			again := needs.RemoteMemory(t.Context())
			if first != again || first.Reason != nil || first.Instance != localInstance || !strings.HasPrefix(first.Addr, "127.0.0.1:") {
				t.Errorf("asked %+v then %+v, want %s at its address both times", first, again, localInstance)
			}
			if n := remote.dials.Load(); n != 1 {
				t.Errorf("the remote memory was dialled %d time(s) for health and a borrower, want 1", n)
			}
			if n := opened.Load(); n != 0 {
				t.Errorf("a local memory was opened %d time(s), want 0", n)
			}
		})
	}
}

func TestADaemonWithItsLocalMemoryHasNoRemoteOneToAsk(t *testing.T) {
	needs := Options{}.healthNeeds(healthSources{messages: clitext.NewMessages(), compaction: &compaction.Policy{}})
	if needs.RemoteMemory != nil {
		t.Fatal("a daemon that runs its own memory asks for a remote one")
	}
}

func TestHealthTellsWhyTheRemoteMemoryDoesNotServe(t *testing.T) {
	plain, named := quickResolver(t, ""), quickResolver(t, "")
	named.SetMemoryInstance(farInstance)
	first, second := announcer{instance: localInstance, addr: servedAddr}, announcer{instance: farInstance, addr: secondAddr}
	cases := map[string]struct {
		cause error
		want  corehealth.Reason
	}{
		"two memories": {plain.rivalMemories(rivals{first: first, second: second}), corehealth.Reason{
			Key:    clitext.RemoteRivalMemories,
			Params: clitext.Params{clitext.ParamFirst: first.String(), clitext.ParamSecond: second.String()},
		}},
		"nobody announced":        {plain.noMemory(context.DeadlineExceeded), corehealth.Reason{Key: clitext.RemoteNoRemote}},
		"named one not announced": {named.noMemory(context.DeadlineExceeded), corehealth.Reason{Key: clitext.RemoteNoInstance, Params: clitext.Params{clitext.ParamInstance: farInstance}}},
		"plaintext far server":    {ErrNATSNeedsTLSURL, corehealth.Reason{Key: clitext.HostFaultNatsNeedsTLSURL}},
		"unreachable":             {errors.New("connection refused"), corehealth.Reason{Key: clitext.HealthRemoteUnreachable, Cause: "connection refused"}},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			registerLocalMemoryTrap(t)
			assertReason(t, unreachableRemoteMemory(tc.cause).health(t.Context()), tc.want)
		})
	}
}

func daemonsMemory() announcer { return announcer{instance: localInstance, addr: servedAddr} }

type stalledMemory struct {
	*fakeMemory
}

func (stalledMemory) Recall(ctx context.Context, _ string, _ int) (contracts.Subgraph, error) {
	<-ctx.Done()
	return contracts.Subgraph{}, ctx.Err()
}

func TestHealthNamesTheMemoryThatStoppedAnswering(t *testing.T) {
	cases := map[string]struct {
		patience  time.Duration
		redialled bool
	}{
		"quick check":               {answerTimeout - time.Second, false},
		"deep check, dialled again": {30 * time.Second, true},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				silent := stalledMemory{remoteVault()}
				daemon := newListeningDaemon(t, "", silent)
				daemon.link = newMemoryLink(silent)
				daemon.link.speaker = daemonsMemory()
				ctx, cancel := context.WithTimeout(t.Context(), tc.patience)
				defer cancel()
				assertReason(t, daemon.health(ctx), corehealth.Reason{Key: clitext.RemoteSilent, Params: daemonsMemory().params()})
				if redialled := daemon.opened > 0; redialled != tc.redialled {
					t.Errorf("the silent memory was dialled again: %v, want %v", redialled, tc.redialled)
				}
			})
		})
	}
}

func TestACallerThatGivesUpIsToldNothingOfTheMemory(t *testing.T) {
	cases := map[string]func(t *testing.T) *RemoteMemory{
		"over the kept connection": func(t *testing.T) *RemoteMemory {
			t.Helper()
			slow := stalledMemory{remoteVault()}
			daemon := newListeningDaemon(t, "", slow)
			daemon.link = newMemoryLink(slow)
			return daemon.RemoteMemory
		},
		"while it opens": func(t *testing.T) *RemoteMemory {
			t.Helper()
			return newListeningDaemon(t, "", stalledMemory{remoteVault()}).RemoteMemory
		},
		"while another caller opens it": func(t *testing.T) *RemoteMemory {
			t.Helper()
			remote := unreachableRemoteMemory(errors.New("unused"))
			remote.turn.Lock()
			t.Cleanup(remote.turn.Unlock)
			return remote
		},
		"once it is heard": func(t *testing.T) *RemoteMemory {
			t.Helper()
			return remoteMemoryThatHeard(t, localInstance)
		},
		"before anyone is heard": func(t *testing.T) *RemoteMemory {
			t.Helper()
			return remoteMemoryThatHeard(t)
		},
	}
	for name, opened := range cases {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				remote := opened(t)
				ctx, cancel := context.WithCancel(t.Context())
				time.AfterFunc(time.Second, cancel)
				_, _, err := remote.borrow(ctx)
				if !errors.Is(err, context.Canceled) {
					t.Fatalf("borrow = %v, want the cancellation of its caller", err)
				}
				if failure, told := errors.AsType[*localized.Error](err); told {
					t.Errorf("told %v of a memory whose caller left", failure)
				}
			})
		})
	}
}

func remoteMemoryThatHeard(t *testing.T, instances ...string) *RemoteMemory {
	t.Helper()
	registerLocalMemoryTrap(t)
	resolver := quickResolver(t, "")
	resolver.settle = AnnounceInterval
	resolver.dialMemory = func(ctx context.Context) (contracts.Memory, error) {
		watch := newRemoteWatch("", func(string) bool { return true }, func(error) {})
		for _, instance := range instances {
			watch.record(announcedAt(instance, servedAddr))
		}
		_, err := resolver.awaitMemory(ctx, watch)
		return nil, err
	}
	return remoteMemoryOf(resolver)
}

func TestHealthTellsThatNewSessionsAreRefusedWhileTwoMemoriesAnnounceThemselves(t *testing.T) {
	served, second := announcedAt(localInstance, servedAddr), announcedAt(farInstance, secondAddr)
	cases := map[string]struct {
		served, second []int
		refused        bool
	}{
		"second goes on":     {every2Seconds(0, 38), every2Seconds(5, 39), true},
		"second left":        {every2Seconds(0, 38), every2Seconds(5, 21), false},
		"nobody heard since": {every2Seconds(0, 20), every2Seconds(5, 21), false},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				daemon := newListeningDaemon(t, "", remoteVault())
				daemon.open(t)
				daemon.hear(speech{served, tc.served}, speech{second, tc.second})
				told := daemon.health(t.Context())
				if told.Instance != localInstance || told.Addr != servedAddr {
					t.Errorf("told %+v, want the memory that goes on serving the daemon", told)
				}
				if tc.refused {
					assertReason(t, told, corehealth.Reason{Key: clitext.RemoteRivalMemories, Params: clitext.Params{
						clitext.ParamFirst: announcerOf(served).String(), clitext.ParamSecond: announcerOf(second).String(),
					}})
				} else if told.Reason != nil {
					t.Errorf("refused for %+v once the second memory left", told.Reason)
				}
				daemon.close(t)
			})
		})
	}
}

func TestHealthTellsWhatTheConnectionWasWaitingForWhenTheTimeRanOut(t *testing.T) {
	t.Run("another caller opens it", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			remote := unreachableRemoteMemory(errors.New("unused"))
			remote.turn.Lock()
			defer remote.turn.Unlock()
			ctx, cancel := context.WithTimeout(t.Context(), time.Second)
			defer cancel()
			assertReason(t, remote.health(ctx), corehealth.Reason{Key: clitext.RemoteWaiting})
		})
	})
	t.Run("a memory was heard and is not settled", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			remote := remoteMemoryThatHeard(t, localInstance)
			ctx, cancel := context.WithTimeout(t.Context(), time.Second)
			defer cancel()
			assertReason(t, remote.health(ctx), corehealth.Reason{Key: clitext.RemoteTooLate, Params: daemonsMemory().params()})
		})
	})
}
