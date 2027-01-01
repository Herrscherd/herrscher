package memorylink

import (
	"context"
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher-contracts/memory"
	"github.com/Herrscherd/herrscher/core/clitext"
)

type countedDials struct {
	*Remote

	dials *atomic.Int32
}

func countedRemoteMemory(t *testing.T, natsURL string) countedDials {
	t.Helper()
	resolver := testResolver(t, true, natsURL)
	resolver.announceKey = testAnnounceKey(t)
	resolver.settle = quickSettle
	var dials atomic.Int32
	resolver.dialMemory = func(ctx context.Context) (memory.Memory, error) {
		dials.Add(1)
		return resolver.dialRemoteMemoryOnce(ctx)
	}
	remote := remoteMemoryOf(resolver)
	t.Cleanup(func() {
		if err := remote.Close(); err != nil {
			t.Errorf("close the remote memory: %v", err)
		}
	})
	return countedDials{Remote: remote, dials: &dials}
}

func remoteMemoryOf(resolver *Resolver) *Remote {
	return NewRemote(clitext.NewMessages(), func() (*Resolver, error) { return resolver, nil })
}

func unreachableRemoteMemory(t *testing.T, cause error) *Remote {
	t.Helper()
	resolver := testResolver(t, true, "")
	resolver.retryAttempts = 1
	resolver.dialMemory = func(context.Context) (memory.Memory, error) { return nil, cause }
	return remoteMemoryOf(resolver)
}

func TestAnUnreachableMemoryIsToldInBothLanguages(t *testing.T) {
	registerLocalMemoryTrap(t)
	_, _, err := unreachableRemoteMemory(t, errors.New("nobody announced a memory")).Borrow(t.Context())
	for lang, want := range map[i18n.Language]string{i18n.English: "remote memory unavailable", i18n.French: "mémoire distante indisponible"} {
		if got := told(lang, err); !strings.Contains(got, want) {
			t.Errorf("told %q in %v, want it to name %q", got, lang, want)
		}
	}
}

func borrowOnce(t *testing.T, source Source) string {
	t.Helper()
	mem, release, err := source.Borrow(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := release.Close(); err != nil {
			t.Error(err)
		}
	}()
	return firstKey(t.Context(), t, mem)
}

func TestSeveralBorrowersShareOneConnection(t *testing.T) {
	registerLocalMemoryTrap(t)
	natsURL, _ := startRemoteMemory(t, remoteVault())
	remote := countedRemoteMemory(t, natsURL)
	for range 3 {
		borrowOnce(t, remote)
	}
	if n := remote.dials.Load(); n != 1 {
		t.Fatalf("the remote memory was dialled %d times for three borrowers, want 1", n)
	}
}

func TestARestartedRemoteMemoryIsReachedAtItsNewAddress(t *testing.T) {
	registerLocalMemoryTrap(t)
	natsURL := startNATS(t)
	stop := announceMemory(t, natsURL, remoteVault())
	defer stop()
	remote := countedRemoteMemory(t, natsURL)
	borrowOnce(t, remote)

	stop()
	restarted := &fakeMemory{nodes: map[string]memory.Node{"skill/after": {Key: "skill/after", Kind: memory.KindSkill}}}
	t.Cleanup(announceMemory(t, natsURL, restarted))

	if got := borrowOnce(t, remote); got != "skill/after" {
		t.Fatalf("read %q after the restart, want what the restarted memory holds", got)
	}
	if n := remote.dials.Load(); n < 2 {
		t.Fatalf("the remote memory was dialled %d time(s), want another dial after the restart", n)
	}
}

func TestADroppedConnectionClosesAfterItsLastBorrower(t *testing.T) {
	mem := newCloseGuardMemory()
	link := newMemoryLink(mem)
	first, second := link.lend(), link.lend()
	link.retire()
	for range 2 {
		if err := first.Close(); err != nil {
			t.Fatal(err)
		}
	}
	if n := mem.closeCalls.Load(); n != 0 {
		t.Fatalf("the connection was closed %d time(s) under its second borrower, want 0", n)
	}
	if err := second.Close(); err != nil {
		t.Fatal(err)
	}
	if n := mem.closeCalls.Load(); n != 1 {
		t.Fatalf("the connection was closed %d time(s) after its last borrower, want 1", n)
	}
}

func TestAMemoryThatDoesNotAnswerIsDialledAgain(t *testing.T) {
	registerLocalMemoryTrap(t)
	silent := &silentMemory{closeGuardMemory: newCloseGuardMemory()}
	offered := []memory.Memory{silent, remoteVault()}
	resolver := testResolver(t, true, "")
	resolver.sleep = func(time.Duration) <-chan time.Time { return time.After(0) }
	resolver.dialMemory = func(context.Context) (memory.Memory, error) {
		mem := offered[0]
		offered = offered[1:]
		return mem, nil
	}
	if got := borrowOnce(t, remoteMemoryOf(resolver)); got != remoteSkillKey {
		t.Fatalf("read %q, want the memory that answers", got)
	}
	if n := silent.closeCalls.Load(); n != 1 {
		t.Fatalf("the silent connection was closed %d time(s), want 1", n)
	}
}

type silentMemory struct {
	*closeGuardMemory
}

func (*silentMemory) Recall(context.Context, string, int) (memory.Subgraph, error) {
	return memory.Subgraph{}, status.Error(codes.Unavailable, "connection refused")
}

func TestBorrowersWaitingOnTheSameDialShareItsFailure(t *testing.T) {
	registerLocalMemoryTrap(t)
	synctest.Test(t, func(t *testing.T) {
		var dials atomic.Int32
		resolver := testResolver(t, true, "")
		resolver.retryAttempts = 1
		resolver.dialMemory = func(context.Context) (memory.Memory, error) {
			dials.Add(1)
			time.Sleep(time.Second)
			return nil, errors.New("nobody announced a memory")
		}
		remote := remoteMemoryOf(resolver)
		var waiting sync.WaitGroup
		for range 3 {
			waiting.Go(func() {
				if _, _, err := remote.Borrow(t.Context()); err == nil {
					t.Error("an unreachable remote memory was lent")
				}
			})
		}
		waiting.Wait()
		if n := dials.Load(); n != 1 {
			t.Fatalf("three borrowers that waited together dialled %d times, want 1", n)
		}
		time.Sleep(time.Second)
		if _, _, err := remote.Borrow(t.Context()); err == nil || dials.Load() != 2 {
			t.Fatalf("a later borrower got err = %v after %d dials, want a dial of its own", err, dials.Load())
		}
	})
}

func TestACallCutByTheRemoteMemoryIsToldInBothLanguages(t *testing.T) {
	registerLocalMemoryTrap(t)
	resolver := testResolver(t, true, "")
	resolver.dialMemory = func(context.Context) (memory.Memory, error) { return remoteVault(), nil }
	_, err := Lend(remoteMemoryOf(resolver))(t.Context(), func(memory.Memory) (contracts.Result, error) {
		return contracts.Result{}, status.Error(codes.Unavailable, "transport is closing")
	})
	for lang, want := range map[i18n.Language]string{i18n.English: "stopped answering", i18n.French: "a cessé de répondre"} {
		if got := told(lang, err); !strings.Contains(got, want) {
			t.Errorf("told %q in %v, want it to say %q", got, lang, want)
		}
	}
}
