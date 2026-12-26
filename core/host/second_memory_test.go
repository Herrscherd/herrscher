package host

import (
	"bytes"
	"context"
	"log/slog"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	natsserver "github.com/nats-io/nats-server/v2/server"

	contracts "github.com/Herrscherd/herrscher-contracts"
	transport "github.com/Herrscherd/herrscher-transport"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/obs"
)

const (
	servedAddr = "127.0.0.1:7000"
	secondAddr = "127.0.0.1:7001"
)

type listeningDaemon struct {
	*RemoteMemory

	resolver        *Resolver
	watch           *remoteWatch
	logged          bytes.Buffer
	opened, stopped int
}

func newListeningDaemon(t *testing.T, instance string, mem contracts.Memory) *listeningDaemon {
	t.Helper()
	registerLocalMemoryTrap(t)
	daemon := &listeningDaemon{resolver: newResolver(clitext.NewMessages(), true, "")}
	daemon.resolver.SetMemoryInstance(instance)
	daemon.resolver.SetLogger(obs.NewLogger(&daemon.logged, slog.LevelInfo))
	daemon.resolver.dialMemory = func(context.Context) (contracts.Memory, error) {
		daemon.opened++
		daemon.watch = newRemoteWatch(instance, func(string) bool { return true }, func(error) {})
		daemon.resolver.listenWhileServing(announcer{instance: localInstance, addr: servedAddr}, daemon.watch, func() { daemon.stopped++ })
		return mem, nil
	}
	daemon.RemoteMemory = remoteMemoryOf(daemon.resolver)
	return daemon
}

func (d *listeningDaemon) open(t *testing.T) {
	t.Helper()
	borrowOnce(t, d.RemoteMemory)
}

func (d *listeningDaemon) close(t *testing.T) {
	t.Helper()
	if err := d.Close(); err != nil {
		t.Fatal(err)
	}
}

func (d *listeningDaemon) warnings() int {
	return strings.Count(d.logged.String(), "a second memory announces itself")
}

type speech struct {
	announcement transport.Announcement
	seconds      []int
}

func (d *listeningDaemon) hear(speeches ...speech) {
	const spoken = 40
	started := time.Now()
	for second := range spoken {
		time.Sleep(time.Until(started.Add(time.Duration(second) * time.Second)))
		for _, speaking := range speeches {
			if slices.Contains(speaking.seconds, second) {
				d.watch.record(speaking.announcement)
			}
		}
	}
}

func every2Seconds(from, to int) []int {
	var seconds []int
	for second := from; second <= to; second += 2 {
		seconds = append(seconds, second)
	}
	return seconds
}

func TestTheDaemonWarnsOncePerSecondMemoryThatAppears(t *testing.T) {
	served, second := announcedAt(localInstance, servedAddr), announcedAt(farInstance, secondAddr)
	cases := map[string]struct {
		instance string
		speeches []speech
		want     int
	}{
		"served alone":           {speeches: []speech{{served, every2Seconds(0, 38)}}},
		"second goes on":         {speeches: []speech{{served, every2Seconds(0, 38)}, {second, every2Seconds(5, 39)}}, want: 1},
		"second misses a beat":   {speeches: []speech{{served, every2Seconds(0, 38)}, {second, slices.Concat(every2Seconds(5, 11), every2Seconds(15, 39))}}, want: 1},
		"second comes back":      {speeches: []speech{{served, every2Seconds(0, 38)}, {second, slices.Concat(every2Seconds(5, 11), every2Seconds(21, 39))}}, want: 2},
		"served starts again":    {speeches: []speech{{served, every2Seconds(0, 10)}, {announcedAt(localInstance, secondAddr), every2Seconds(11, 39)}}},
		"second takes over":      {speeches: []speech{{served, every2Seconds(0, 10)}, {second, every2Seconds(11, 39)}}},
		"second under one name":  {speeches: []speech{{served, every2Seconds(0, 38)}, {announcedAt(localInstance, secondAddr), every2Seconds(5, 39)}}, want: 1},
		"served named by config": {instance: localInstance, speeches: []speech{{served, every2Seconds(0, 38)}, {announcedAt(localInstance, secondAddr), every2Seconds(5, 39)}}},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				daemon := newListeningDaemon(t, tc.instance, remoteVault())
				daemon.open(t)
				daemon.hear(tc.speeches...)
				if got := daemon.warnings(); got != tc.want {
					t.Errorf("warned %d time(s), want %d: %s", got, tc.want, daemon.logged.String())
				}
				daemon.close(t)
			})
		})
	}
}

func TestTheWarningSaysWhichMemoryGoesOnAndWhatToSet(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		daemon := newListeningDaemon(t, "", remoteVault())
		daemon.open(t)
		daemon.hear(speech{announcedAt(localInstance, servedAddr), every2Seconds(0, 8)}, speech{announcedAt(farInstance, secondAddr), every2Seconds(1, 9)})
		logged := strings.ReplaceAll(daemon.logged.String(), `\"`, "")
		for _, part := range []string{"level=WARN", "HERRSCHER_MEMORY_INSTANCE", `serving="memory-0 (127.0.0.1:7000)"`, `second="memory-far (127.0.0.1:7001)"`} {
			if !strings.Contains(logged, part) {
				t.Errorf("logged %q, want %q in it", logged, part)
			}
		}
		daemon.close(t)
	})
}

func TestADaemonWhoseMemoryIsNamedDoesNotListenOnceItIsOpen(t *testing.T) {
	daemon := newListeningDaemon(t, localInstance, remoteVault())
	daemon.open(t)
	if daemon.stopped != 1 {
		t.Fatalf("stopped listening %d time(s) once the named memory was open, want 1", daemon.stopped)
	}
	daemon.close(t)
}

func TestTheDaemonStopsListeningWhenItGivesItsMemoryBack(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		daemon := newListeningDaemon(t, "", remoteVault())
		daemon.open(t)
		if daemon.stopped != 0 {
			t.Fatal("the daemon stopped listening as soon as its memory was open")
		}
		daemon.close(t)
		daemon.hear(speech{announcedAt(localInstance, servedAddr), every2Seconds(0, 8)}, speech{announcedAt(farInstance, secondAddr), every2Seconds(1, 9)})
		if daemon.stopped != 1 || daemon.warnings() != 0 {
			t.Fatalf("stopped listening %d time(s) then warned %d time(s), want 1 and 0", daemon.stopped, daemon.warnings())
		}
	})
}

func TestAMemoryThatNeverAnswersLeavesNoListeningNorWarning(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const tries = 2
		served, second := announcedAt(localInstance, servedAddr), announcedAt(farInstance, secondAddr)
		daemon := newListeningDaemon(t, "", &silentMemory{closeGuardMemory: newCloseGuardMemory()})
		daemon.resolver.retryAttempts = tries
		daemon.resolver.sleep = func(time.Duration) <-chan time.Time {
			daemon.hear(speech{served, every2Seconds(0, 8)}, speech{second, every2Seconds(1, 9)})
			return time.After(0)
		}
		if _, _, err := daemon.borrow(t.Context()); err == nil {
			t.Fatal("a silent memory was lent")
		}
		if daemon.opened != tries || daemon.stopped != tries {
			t.Fatalf("stopped %d of the %d listenings opened, want %d", daemon.stopped, daemon.opened, tries)
		}
		if daemon.warnings() != 0 {
			t.Fatalf("a memory that does not answer was said to go on serving: %s", daemon.logged.String())
		}
	})
}

func TestTheConnectionThatFoundTheMemoryIsTheOneThatListens(t *testing.T) {
	registerLocalMemoryTrap(t)
	server := startNATSServer(t, &natsserver.Options{Host: "127.0.0.1", Port: -1})
	t.Cleanup(announceMemory(t, server.ClientURL(), remoteVault()))
	announcers := server.NumClients()
	remote := countedRemoteMemory(t, server.ClientURL())
	borrowOnce(t, remote)
	if got := server.NumClients(); got != announcers+1 {
		t.Fatalf("the open memory holds %d connection(s) to NATS, want 1", got-announcers)
	}
	if err := remote.Close(); err != nil {
		t.Fatal(err)
	}
	awaitSignal(t, pollEvery(t, time.Millisecond), "the daemon leaves NATS", func() bool { return server.NumClients() == announcers })
}
