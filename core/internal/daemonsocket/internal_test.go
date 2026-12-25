package daemonsocket

import (
	"encoding/json"
	"runtime"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Herrscherd/herrscher-contracts/protocol"
)

func TestAnUnencodableResponseBecomesACommandFailure(t *testing.T) {
	var resp protocol.CommandResponse
	if err := json.Unmarshal(encode(&protocol.CommandResponse{Protocol: protocol.Version, Code: "boom"}), &resp); err != nil {
		t.Fatalf("the fallback line does not decode: %v", err)
	}
	if resp.Protocol != protocol.Version || resp.Code != protocol.ErrorCommandFailed || resp.Err == nil {
		t.Fatalf("fallback response = %+v, want protocol %d, code %q and an error text", resp, protocol.Version, protocol.ErrorCommandFailed)
	}
}

func TestAnUnfinishedJoinLeavesNoGoroutineBehind(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var running handlers
		running.add()
		before := runtime.NumGoroutine()
		if running.joinWithin(10 * time.Millisecond) {
			t.Fatal("a command that never ends joined")
		}
		synctest.Wait()
		if after := runtime.NumGoroutine(); after > before {
			t.Fatalf("the join left %d goroutines behind", after-before)
		}
		running.done()
	})
}

func TestTheJoinWakesWhenTheCommandEndsInsideTheBudget(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var running handlers
		running.add()
		budget := 2 * time.Second
		joined := make(chan bool, 1)
		started := time.Now()
		go func() { joined <- running.joinWithin(budget) }()
		synctest.Wait()
		running.done()
		if !<-joined {
			t.Fatal("the join did not wake when the command ended inside the budget")
		}
		if elapsed := time.Since(started); elapsed >= budget {
			t.Fatalf("the join woke after %v, want before the %v deadline", elapsed, budget)
		}
	})
}

func TestASecondBusyPeriodIsJoinedOnItsOwn(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var running handlers
		running.add()
		running.done()
		running.add()
		if running.joinWithin(50 * time.Millisecond) {
			t.Fatal("a second busy period joined at once while its command still runs")
		}
		running.done()
	})
}
