package host

import (
	"context"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/internal/session/bridgelink"
)

type budgetedTurn struct {
	toBridge, fromBridge chan contracts.Event
	mu                   sync.Mutex
	tapped               []contracts.Event
	stop                 context.CancelFunc
}

func statusText(e contracts.Event) string {
	if e.Notice != nil {
		return clitext.RenderNotice(i18n.French, *e.Notice)
	}
	return e.Text
}

func (b *budgetedTurn) sawStatus(want string) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	for idx := range b.tapped {
		e := b.tapped[idx]
		if e.T == eventwire.EventStatus && strings.Contains(statusText(e), want) {
			return true
		}
	}
	return false
}

func (b *budgetedTurn) awaitStatus(t *testing.T, want string) {
	t.Helper()
	requireSettled(t, func() bool { return b.sawStatus(want) }, "a status telling why the turn was interrupted")
}

func startBudgetedTurn(t *testing.T, headroom uint64) *budgetedTurn {
	t.Helper()
	a := &fanRecorder{}
	a.feed("compute something expensive")

	toBridge := make(chan contracts.Event, 8)
	fromBridge := make(chan contracts.Event, 8)
	b := &budgetedTurn{toBridge: toBridge, fromBridge: fromBridge}
	d := testDriver(driverNeeds{
		name:      "s1",
		following: followedBy(contracts.GatewaySet{Gateway: a, Reader: a}),
		link:      bridgelink.New(toBridge, fromBridge),
		operator:  fixedLanguageSource(i18n.French),
		publish: func(e contracts.Event) {
			b.mu.Lock()
			b.tapped = append(b.tapped, e)
			b.mu.Unlock()
		},
		gate: fixedGate{headroom: headroom, capped: true},
	})

	ctx, cancel := context.WithCancel(context.Background())
	b.stop = cancel
	startDriver(ctx, t, d)

	select {
	case in := <-toBridge:
		if in.T != eventwire.EventInput {
			t.Fatalf("first frame to the bridge = %+v, want input", in)
		}
	case <-time.After(time.Second):
		t.Fatal("driver never opened a turn")
	}
	return b
}

func TestRunawayTurnInterruptedOnTokenCap(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := startBudgetedTurn(t, 100)
		defer b.stop()

		b.fromBridge <- contracts.Event{T: eventwire.EventChunk, Text: "thinking hard", Tokens: 80, TokensIn: 40}

		deadline := time.After(time.Second)
		for {
			select {
			case ev := <-b.toBridge:
				if ev.T == eventwire.EventInterrupt {
					b.awaitStatus(t, "interrompu")
					return
				}
			case <-deadline:
				t.Fatal("runaway turn was never interrupted")
			}
		}
	})
}

func TestBudgetedTurnUnderHeadroomRunsOn(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := startBudgetedTurn(t, 100)
		defer b.stop()

		b.fromBridge <- contracts.Event{T: eventwire.EventChunk, Text: "cheap", Tokens: 10, TokensIn: 5}
		b.fromBridge <- contracts.Event{T: eventwire.EventStatus, Text: "no usage reported"}
		b.fromBridge <- contracts.Event{T: eventwire.EventReply, Text: "done", Done: true, Tokens: 10, TokensIn: 5}

		synctest.Wait()
		select {
		case ev := <-b.toBridge:
			t.Fatalf("turn under headroom must not be interrupted, got %+v", ev)
		default:
		}
	})
}

func TestRunawayTurnInterruptedOnce(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := startBudgetedTurn(t, 100)
		defer b.stop()

		for range 3 {
			b.fromBridge <- contracts.Event{T: eventwire.EventChunk, Text: "more", Tokens: 200, TokensIn: 100}
		}

		interrupts := 0
		deadline := time.After(500 * time.Millisecond)
		for {
			select {
			case ev := <-b.toBridge:
				if ev.T == eventwire.EventInterrupt {
					interrupts++
				}
			case <-deadline:
				if interrupts != 1 {
					t.Fatalf("interrupt frames = %d, want exactly 1", interrupts)
				}
				return
			}
		}
	})
}
