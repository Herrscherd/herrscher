package host

import (
	"io"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/internal/approval"
)

func TestAnswerApprovalPickIsSessionScoped(t *testing.T) {
	approvalTab := newApprovalTableWithNoMountedLeaf(io.Discard)
	cases := []struct {
		name     string
		owner    string
		clicker  string
		swallowd bool
		answered bool
	}{
		{name: "own session answers", owner: "alpha", clicker: "alpha", swallowd: true, answered: true},
		{name: "other session cannot answer", owner: "alpha", clicker: "beta", swallowd: false, answered: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := newTestPendingApproval(tc.owner)
			defer registerTestApproval(t, approvalTab, p)()
			handled, err := answerApprovalPick(approvalTab, tc.clicker, approvalPickPrefix+p.id+":allow")
			if err != nil {
				t.Fatal(err)
			}
			if handled != tc.swallowd {
				t.Fatalf("answerApprovalPick handled = %v, want %v", handled, tc.swallowd)
			}
			assertSettlement(t, p, tc.answered)
		})
	}
}

func newTestPendingApproval(session string) *pendingApproval {
	return &pendingApproval{
		id:       newApprovalID(),
		session:  session,
		req:      approval.Request{Tool: "Bash"},
		asked:    time.Now(),
		deadline: time.Now().Add(time.Hour),
		answer:   make(chan approvalVerdict, 1),
	}
}

func registerTestApproval(t *testing.T, approvalTab *approvalTable, p *pendingApproval) func() {
	t.Helper()
	release, refusal := registerApproval(approvalTab, p)
	if refusal.refused() {
		t.Fatalf("registerApproval refused: %s", refusal.key)
	}
	return release
}

func assertSettlement(t *testing.T, p *pendingApproval, answered bool) {
	t.Helper()
	select {
	case v := <-p.answer:
		if !answered {
			t.Fatalf("request settled by a foreign session: %v", v.decision)
		}
	default:
		if answered {
			t.Fatal("request not settled by its own session")
		}
	}
}

func TestDriverEnqueueIsBounded(t *testing.T) {
	cases := []struct {
		name string
		call func(*sessionDriver) bool
	}{
		{name: "seed", call: func(d *sessionDriver) bool { return d.Seed("task") }},
		{name: "pick", call: func(d *sessionDriver) bool { return d.Pick("value") }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			d := newSessionDriver(newHostMessages(), clitext.NewMessages(), "full", nil, make(chan contracts.Event, 1), make(chan contracts.Event), io.Discard)
			d.enqueueTimeout = 50 * time.Millisecond
			for d.queue.pending() < d.queue.limit {
				mustPush(t, d.queue, queued{ev: contracts.Event{T: eventwire.EventInput}})
			}
			done := make(chan bool, 1)
			go func() { done <- tc.call(d) }()
			select {
			case ok := <-done:
				if ok {
					t.Fatal("enqueue reported success on a full queue")
				}
			case <-time.After(2 * time.Second):
				t.Fatal("enqueue blocked forever on a full queue")
			}
		})
	}
}

func TestGoDeadDoesNotHoldTheHubLockWhileWaiting(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		stuck := make(chan struct{})
		h := testHub(t, &hub{classOf: noConnectorVerbs, messages: newHostMessages(), cliMessages: clitext.NewMessages(), warnings: io.Discard, live: make(map[string]liveSession), teardownGrace: 100 * time.Millisecond})
		h.live["wedged"] = liveSession{cancel: func() {}, done: stuck, release: func() {}}

		returned := make(chan struct{})
		go func() { h.goDead("wedged"); close(returned) }()

		synctest.Wait()
		if !h.mu.TryLock() {
			t.Fatal("h.mu held while waiting for a wedged teardown")
		}
		h.mu.Unlock()

		<-returned
		h.mu.Lock()
		_, still := h.live["wedged"]
		h.mu.Unlock()
		if still {
			t.Fatal("wedged session name never released")
		}
	})
}

func TestApprovalIDsAreRandomAndWellFormed(t *testing.T) {
	const base32Alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZ234567"
	const idLength = 26
	seen := make(map[string]bool, 4096)
	for range 4096 {
		id := newApprovalID()
		if len(id) != idLength {
			t.Fatalf("newApprovalID() = %q, want %d characters", id, idLength)
		}
		if strings.IndexFunc(id, func(r rune) bool { return !strings.ContainsRune(base32Alphabet, r) }) != -1 {
			t.Fatalf("newApprovalID() = %q, not base32", id)
		}
		if seen[id] {
			t.Fatalf("newApprovalID() repeated %q within 4096 draws", id)
		}
		seen[id] = true
	}
}
