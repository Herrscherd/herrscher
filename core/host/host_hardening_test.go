package host

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/fleet"
	"github.com/Herrscherd/herrscher/core/internal/runner"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const zeroDigest = "0000000000000000000000000000000000000000000000000000000000000000"

func fakeSSH(t *testing.T, body string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the fake ssh is a shell script")
	}
	dir := t.TempDir()
	script := "#!/bin/sh\nif [ \"$1\" = \"-V\" ]; then echo OpenSSH_10.6p2 >&2; exit 0; fi\n" + body + "\n"
	if err := os.WriteFile(filepath.Join(dir, "ssh"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
}

func TestConcurrentCreatesOnACappedHostTakeOnePlaceEach(t *testing.T) {
	p := placerWith(t, fleet.Host{AllProjects: true, Name: "build1", SSH: "me@build1", Workspace: "/srv", Bin: "/bin/herrscher", MaxSessions: 1}, "")
	const racers = 20
	var wg sync.WaitGroup
	var mu sync.Mutex
	admitted := 0
	for range racers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := p.Ready(t.Context(), "build1")
			if err != nil {
				if !errors.Is(err, fleet.ErrFull) {
					t.Error(err)
				}
				return
			}
			mu.Lock()
			admitted++
			mu.Unlock()
		}()
	}
	wg.Wait()
	if admitted != 1 {
		t.Fatalf("a cap of one must admit one of %d concurrent creates, admitted %d", racers, admitted)
	}
}

func waitForQueue(t *testing.T, p hostPlacer, name string, want int) {
	t.Helper()
	awaitSignal(t, pollEvery(t, time.Millisecond), fmt.Sprintf("queue of %s holds %d waiters", name, want), func() bool {
		p.queue.mu.Lock()
		defer p.queue.mu.Unlock()
		return len(p.queue.waiting[name]) == want
	})
}

func TestWaitersAreAdmittedInArrivalOrder(t *testing.T) {
	p := placerWith(t, fleet.Host{AllProjects: true, Name: "build1", SSH: "me@build1", Workspace: "/srv", Bin: "/bin/herrscher", MaxSessions: 1, WhenFull: fleet.FullWait}, "")
	p.waitLimit, p.pollInterval = 10*time.Second, time.Millisecond
	if err := p.st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "run-a", Host: "build1"}, nil); err != nil {
		t.Fatal(err)
	}
	type outcome struct {
		slot *state.HostSlot
		err  error
	}
	first, second := make(chan outcome, 1), make(chan outcome, 1)
	go func() {
		slot, err := p.Ready(t.Context(), "build1")
		first <- outcome{slot, err}
	}()
	waitForQueue(t, p, "build1", 1)
	go func() {
		slot, err := p.Ready(t.Context(), "build1")
		second <- outcome{slot, err}
	}()
	waitForQueue(t, p, "build1", 2)
	if _, err := p.st.RemoveSession("run-a"); err != nil {
		t.Fatal(err)
	}
	got := <-first
	if got.err != nil {
		t.Fatalf("the first waiter must get the freed place, got %v", got.err)
	}
	select {
	case late := <-second:
		t.Fatalf("the second waiter must not take the place the first one holds, got %v", late.err)
	case <-time.After(100 * time.Millisecond):
	}
	got.slot.Release()
	late := <-second
	if late.err != nil {
		t.Fatalf("the second waiter must get the place once the first releases it, got %v", late.err)
	}
	late.slot.Release()
}

func TestBinaryCheckAtAdmissionRetriesOnlyWhenSSHCannotReach(t *testing.T) {
	cases := []struct {
		name            string
		body            string
		wantUnreachable bool
		wantErr         error
	}{
		{"ssh cannot reach the host", "exit 255", true, nil},
		{"the digest tool fails on the host", "exit 1", false, runner.ErrDigestCommand},
		{"the digest answers nothing usable", "echo nothing-usable", false, runner.ErrDigestUnreadable},
		{"the digest differs from the record", "echo " + zeroDigest + "  /bin/herrscher", false, runner.ErrBinaryChanged},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fakeSSH(t, tc.body)
			p := productionPlacerWithLayout(t, fleet.Host{AllProjects: true, Name: "build1", SSH: "me@build1", Bin: "/bin/herrscher", BinSHA256: strings.Repeat("f", 64)}, testRuntime(t))
			host, _ := p.st.FindHost("build1")
			err := p.verifyBinary(t.Context(), host, runner.SSH{Target: host.SSH})
			if err == nil {
				t.Fatal("a binary that cannot be confirmed must refuse the launch")
			}
			if got := errors.Is(err, errHostUnreachable); got != tc.wantUnreachable {
				t.Fatalf("unreachable = %v, want %v: %v", got, tc.wantUnreachable, err)
			}
			if tc.wantErr != nil && !errors.Is(err, tc.wantErr) {
				t.Fatalf("want %v, got %v", tc.wantErr, err)
			}
		})
	}
}
