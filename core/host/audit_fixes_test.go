package host

import (
	"errors"
	"io"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/session/live"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/approval/approvaldesk"
	"github.com/Herrscherd/herrscher/core/internal/approval/approvalview"
	"github.com/Herrscherd/herrscher/core/internal/session/backlog"
	"github.com/Herrscherd/herrscher/core/internal/session/bridgelink"
)

func TestAnswerApprovalPickIsSessionScoped(t *testing.T) {
	approvalTab := testApprovals(t)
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
			p := askAndWait(t, approvalTab, tc.owner, approval.Request{Tool: "Bash"})
			handled, err := approvalview.AnswerPick(clitext.NewMessages(), approvalTab, tc.clicker, approvalview.Pick(p.id, approvaldesk.Once), false)
			if errors.Is(err, approvalview.ErrPickNotOwned) == tc.answered {
				t.Fatalf("err = %v, want a refusal only for a request of another session", err)
			}
			if handled != tc.swallowd {
				t.Fatalf("AnswerPick handled = %v, want %v", handled, tc.swallowd)
			}
			assertSettlement(t, p, tc.answered)
		})
	}
}

func TestDriverEnqueueIsBounded(t *testing.T) {
	cases := []struct {
		name string
		call func(*live.Session) bool
	}{
		{name: "seed", call: func(d *live.Session) bool { return d.Engine.Seed("task", backlog.Handoff{}) == nil }},
		{name: "pick", call: func(d *live.Session) bool { return d.Engine.Pick("value") == nil }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			d := testDriver(driverNeeds{
				name:           "full",
				link:           bridgelink.New(make(chan contracts.Event, 1), make(chan contracts.Event)),
				enqueueTimeout: 50 * time.Millisecond,
			})
			for d.Backlog.Len() < turnQueueCapacity {
				mustPush(t, d.Backlog, backlog.Item{Event: contracts.Event{T: eventwire.EventInput}})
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
		h := testHub(t, &hub{messages: clitext.NewMessages(), warnings: io.Discard, live: make(map[string]liveSession), teardownGrace: 100 * time.Millisecond})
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
