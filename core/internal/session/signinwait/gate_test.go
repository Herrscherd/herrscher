package signinwait_test

import (
	"context"
	"slices"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/session/signinwait"
)

const (
	waitLimit    = time.Minute
	withdrawWait = time.Second
	person       = "alex"
)

type desk struct {
	mu        sync.Mutex
	pending   []string
	arrivals  *signinwait.Arrivals
	asked     [][]string
	gaveUp    [][]string
	withdrawn int
	refused   error
}

func newDesk(pending ...string) *desk {
	return &desk{pending: pending, arrivals: signinwait.NewArrivals()}
}

func (d *desk) gate() *signinwait.Gate {
	return signinwait.NewGate(signinwait.Needs{
		Pending: func(context.Context) []string { return d.unsigned() },
		Arrival: func() <-chan struct{} { return d.arrivals.Next(person) },
		Ask: func(_ context.Context, servers []string) func(context.Context) {
			d.asked = append(d.asked, servers)
			return func(ctx context.Context) {
				d.withdrawn++
				d.refused = ctx.Err()
			}
		},
		GiveUp:       func(_ context.Context, servers []string) { d.gaveUp = append(d.gaveUp, servers) },
		Limit:        waitLimit,
		WithdrawWait: withdrawWait,
	})
}

func (d *desk) unsigned() []string {
	d.mu.Lock()
	defer d.mu.Unlock()
	return slices.Clone(d.pending)
}

func (d *desk) signInUnannounced(server string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.pending = slices.DeleteFunc(d.pending, func(name string) bool { return name == server })
}

func (d *desk) signIn(server string) {
	d.signInUnannounced(server)
	d.arrivals.Signal(person)
}

func awaitInBackground(ctx context.Context, gate *signinwait.Gate) <-chan signinwait.Outcome {
	done := make(chan signinwait.Outcome, 1)
	go func() { done <- gate.Await(ctx) }()
	synctest.Wait()
	return done
}

func requireHeld(t *testing.T, done <-chan signinwait.Outcome) {
	t.Helper()
	synctest.Wait()
	select {
	case outcome := <-done:
		t.Fatalf("the turn was let go with %v, want it held", outcome)
	default:
	}
}

func requireOutcome(t *testing.T, done <-chan signinwait.Outcome, want signinwait.Outcome) {
	t.Helper()
	synctest.Wait()
	select {
	case outcome := <-done:
		if outcome != want {
			t.Fatalf("outcome = %v, want %v", outcome, want)
		}
	default:
		t.Fatalf("the turn is still held, want %v", want)
	}
}

func (d *desk) requireWithdrawnOnce(t *testing.T) {
	t.Helper()
	if d.withdrawn != 1 {
		t.Fatalf("the request was taken back %d times, want 1", d.withdrawn)
	}
	if d.refused != nil {
		t.Fatalf("the request was taken back under a context already over: %v", d.refused)
	}
}

func TestATurnWithNothingToSignInRunsWithoutAskingAnyone(t *testing.T) {
	d := newDesk()
	if outcome := d.gate().Await(t.Context()); outcome != signinwait.Ready {
		t.Fatalf("outcome = %v, want ready", outcome)
	}
	if len(d.asked) != 0 || d.withdrawn != 0 {
		t.Fatalf("asked %v and withdrew %d times, want neither", d.asked, d.withdrawn)
	}
}

func TestAnOpenGateHoldsNoTurn(t *testing.T) {
	gate := signinwait.Open()
	gate.Interrupt()
	if outcome := gate.Await(t.Context()); outcome != signinwait.Ready {
		t.Fatalf("outcome = %v, want ready", outcome)
	}
}

func TestATurnIsHeldUntilEveryServerIsSignedIn(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		d := newDesk("agenda", "drive")
		done := awaitInBackground(t.Context(), d.gate())
		requireHeld(t, done)

		d.signIn("agenda")
		requireHeld(t, done)

		d.signIn("drive")
		requireOutcome(t, done, signinwait.Ready)
		if len(d.asked) != 1 || !slices.Equal(d.asked[0], []string{"agenda", "drive"}) {
			t.Fatalf("asked %v, want both servers asked for once", d.asked)
		}
		d.requireWithdrawnOnce(t)
	})
}

func TestACancelledTurnStopsWaiting(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		d := newDesk("agenda")
		ctx, cancel := context.WithCancel(t.Context())
		done := awaitInBackground(ctx, d.gate())
		requireHeld(t, done)

		cancel()

		requireOutcome(t, done, signinwait.Stopped)
		d.requireWithdrawnOnce(t)
	})
}

func TestAnInterruptEndsOnlyTheTurnBeingHeld(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		d := newDesk("agenda")
		gate := d.gate()
		gate.Interrupt()
		done := awaitInBackground(t.Context(), gate)
		requireHeld(t, done)

		gate.Interrupt()
		gate.Interrupt()

		requireOutcome(t, done, signinwait.Interrupted)
		d.requireWithdrawnOnce(t)
	})
}

func TestAWaitThatLastsTooLongIsGivenUp(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		d := newDesk("agenda", "drive")
		done := awaitInBackground(t.Context(), d.gate())
		d.signIn("agenda")
		time.Sleep(waitLimit - time.Nanosecond)
		requireHeld(t, done)

		time.Sleep(time.Nanosecond)

		requireOutcome(t, done, signinwait.Expired)
		if len(d.gaveUp) != 1 || !slices.Equal(d.gaveUp[0], []string{"drive"}) {
			t.Fatalf("gave up on %v, want only the server still to sign in", d.gaveUp)
		}
		d.requireWithdrawnOnce(t)
	})
}

func TestAServerSignedInUnannouncedIsSeenAtTheLimit(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		d := newDesk("agenda")
		done := awaitInBackground(t.Context(), d.gate())
		d.signInUnannounced("agenda")
		time.Sleep(waitLimit)

		requireOutcome(t, done, signinwait.Ready)
		if len(d.gaveUp) != 0 {
			t.Fatalf("gave up on %v, want nothing", d.gaveUp)
		}
	})
}
