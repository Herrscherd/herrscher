package bridgelink

import (
	"context"
	"errors"
	"strconv"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/testsupport/eventview"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

type bridge struct {
	link *Link
	to   chan contracts.Event
	from chan contracts.Event
}

func started(ctx context.Context, t *testing.T, requests int) bridge {
	t.Helper()
	to, from := make(chan contracts.Event, requests), make(chan contracts.Event)
	link := New(to, from)
	if err := link.Start(ctx); err != nil {
		t.Fatal(err)
	}
	return bridge{link: link, to: to, from: from}
}

func (b bridge) sendTurnFrames(count int) {
	for index := range count {
		b.from <- contracts.Event{Body: contracts.ChunkEvent{Text: strconv.Itoa(index)}}
	}
}

func (b bridge) readTurnFrames(t *testing.T, count int) {
	t.Helper()
	for want := range count {
		if frame := <-b.link.Frames(); eventview.Of(frame).Text != strconv.Itoa(want) {
			t.Fatalf("turn frame %d = %q: frames reordered or lost", want, eventview.Of(frame).Text)
		}
	}
}

func (b bridge) start(ctx context.Context, call Call) <-chan error {
	result := make(chan error, 1)
	go func() { result <- b.link.Exchange(ctx, call) }()
	return result
}

func callNamed(who string) Call {
	return Call{
		Request: contracts.Event{Body: contracts.CompactEvent{CallID: who}},
		Ended:   context.Cause,
		Answer:  func(contracts.Event) (bool, error) { return true, nil },
	}
}

func answerTo(who string) contracts.Event {
	return contracts.Event{Body: contracts.CompactResultEvent{CallID: who}}
}

func TestStartingAgainKeepsASingleReader(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := started(t.Context(), t, 0)
		for range 4 {
			if err := b.link.Start(t.Context()); err != nil {
				t.Fatal(err)
			}
		}
		go b.sendTurnFrames(20)
		b.readTurnFrames(t, 20)
	})
}

func TestALinkWhoseReaderHasEndedRefusesARestartAndACall(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, stop := context.WithCancel(t.Context())
		b := started(ctx, t, 1)
		stop()
		synctest.Wait()
		if err := b.link.Start(t.Context()); !errors.Is(err, ErrStopped) {
			t.Fatalf("restart = %v, want ErrStopped", err)
		}
		if err := b.link.Exchange(t.Context(), callNamed("c1")); !errors.Is(err, ErrStopped) {
			t.Fatalf("call = %v, want ErrStopped", err)
		}
		if len(b.to) != 0 {
			t.Fatal("a request reached the bridge with nobody to read its answer")
		}
	})
}

func TestTheFramesEndWithTheBridgeOnceAllAreRead(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := started(t.Context(), t, 0)
		b.sendTurnFrames(3)
		close(b.from)
		b.readTurnFrames(t, 3)
		if frame, open := <-b.link.Frames(); open {
			t.Fatalf("got %+v once the bridge closed, want the end of the frames", frame)
		}
	})
}

func TestTheBridgeWaitsOnceTheTurnIsTooFarBehind(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := started(t.Context(), t, 0)
		b.sendTurnFrames(Backlog)
		synctest.Wait()
		select {
		case b.from <- contracts.Event{Body: contracts.ChunkEvent{Text: strconv.Itoa(Backlog)}}:
			t.Fatal("the link took a frame past its backlog: it keeps frames without bound")
		default:
		}
		b.readTurnFrames(t, Backlog)
		b.sendTurnFrames(1)
		b.readTurnFrames(t, 1)
	})
}

func TestAnAnswerOvertakesTheTurnBacklog(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := started(t.Context(), t, 1)
		b.sendTurnFrames(Backlog)
		result := b.start(t.Context(), callNamed("c1"))
		<-b.to
		b.from <- answerTo("c1")
		if err := <-result; err != nil {
			t.Fatalf("call = %v, want its answer", err)
		}
		b.readTurnFrames(t, Backlog)
	})
}

func TestEachAnswerGoesToItsOwnCall(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := started(t.Context(), t, 2)
		first, second := b.start(t.Context(), callNamed("c1")), b.start(t.Context(), callNamed("c2"))
		<-b.to
		<-b.to
		b.from <- answerTo("nobody")
		b.from <- answerTo("c2")
		if err := <-second; err != nil {
			t.Fatal(err)
		}
		select {
		case err := <-first:
			t.Fatalf("the first call ended on the answer to the second: %v", err)
		default:
		}
		b.from <- answerTo("c1")
		if err := <-first; err != nil {
			t.Fatal(err)
		}
	})
}

func TestEachHistoryAnswerGoesToItsOwnCall(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := started(t.Context(), t, 2)
		first, second := b.start(t.Context(), historyCallNamed("h1")), b.start(t.Context(), historyCallNamed("h2"))
		<-b.to
		<-b.to
		b.from <- historyAnswerTo("h2")
		if err := <-second; err != nil {
			t.Fatal(err)
		}
		select {
		case err := <-first:
			t.Fatalf("the first history call ended on the answer to the second: %v", err)
		default:
		}
		b.from <- historyAnswerTo("h1")
		if err := <-first; err != nil {
			t.Fatal(err)
		}
	})
}

func historyCallNamed(who string) Call {
	return Call{
		Request: contracts.Event{Body: contracts.HistoryReadEvent{CallID: who}},
		Ended:   context.Cause,
		Answer:  func(contracts.Event) (bool, error) { return true, nil },
	}
}

func historyAnswerTo(who string) contracts.Event {
	return contracts.Event{Body: contracts.HistoryEvent{CallID: who}}
}

func TestAtTheCeilingACallTheBridgeHasNotReceivedIsRefused(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := started(t.Context(), t, 0)
		gaveUp := false
		call := callNamed("c1")
		call.GivenUp = func() { gaveUp = true }
		result := b.start(t.Context(), call)
		synctest.Wait()
		b.sendTurnFrames(Ceiling)
		if err := <-result; !errors.Is(err, ErrFull) {
			t.Fatalf("call = %v, want ErrFull", err)
		}
		for range 20 {
			if err := b.link.Exchange(t.Context(), call); !errors.Is(err, ErrFull) {
				t.Fatalf("call at the ceiling = %v, want ErrFull", err)
			}
		}
		if gaveUp {
			t.Fatal("a call the bridge never received was given up on its side")
		}
	})
}

func TestTheCeilingComesBeforeABridgeReadyToReceive(t *testing.T) {
	link := New(make(chan contracts.Event, 64), nil)
	full := make(chan struct{})
	close(full)
	for range 200 {
		if err := link.request(t.Context(), callNamed("c1"), waiter{full: full}); !errors.Is(err, ErrFull) {
			t.Fatalf("request = %v, want ErrFull", err)
		}
	}
	if got := len(link.to); got != 0 {
		t.Fatalf("%d requests reached the bridge past the ceiling, want none", got)
	}
}

func TestAtTheCeilingACallTheBridgeHasReceivedIsGivenUp(t *testing.T) {
	errOwn := errors.New("the caller's own failure")
	for name, tt := range map[string]struct{ overflow, want error }{
		"by default":          {want: ErrFullAfterSend},
		"with its own reason": {overflow: errOwn, want: errOwn},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				b := started(t.Context(), t, 1)
				gaveUp := 0
				call := callNamed("c1")
				call.Overflow = tt.overflow
				call.GivenUp = func() { gaveUp++ }
				result := b.start(t.Context(), call)
				<-b.to
				b.sendTurnFrames(Ceiling)
				if err := <-result; !errors.Is(err, tt.want) {
					t.Fatalf("call = %v, want %v", err, tt.want)
				}
				if gaveUp != 1 {
					t.Fatalf("the call was given up %d times, want once", gaveUp)
				}
			})
		})
	}
}

func TestACallEndsAtItsDeadlineWithItsOwnCause(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		errLate := errors.New("no answer in time")
		b := started(t.Context(), t, 1)
		gaveUp := false
		call := callNamed("c1")
		call.Timeout, call.TimeoutCause = time.Minute, errLate
		call.GivenUp = func() { gaveUp = true }
		if err := b.link.Exchange(t.Context(), call); !errors.Is(err, errLate) {
			t.Fatalf("call = %v, want its timeout cause", err)
		}
		if !gaveUp {
			t.Fatal("the bridge was left working on a call nobody waits for")
		}
	})
}

func TestAHangUpEndsASendAndACall(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := started(t.Context(), t, 0)
		b.link.HangUp()
		b.link.HangUp()
		if b.link.Send(t.Context(), contracts.Event{}) {
			t.Fatal("an event was handed to a bridge that hung up")
		}
		b.link.HangUp()
		if err := b.link.Exchange(t.Context(), callNamed("c1")); !errors.Is(err, ErrGone) {
			t.Fatalf("call = %v, want ErrGone", err)
		}
	})
}

func TestAForgottenHangUpNoLongerCounts(t *testing.T) {
	link := New(nil, nil)
	link.ForgetHangUp()
	link.HangUp()
	link.ForgetHangUp()
	select {
	case <-link.Gone():
		t.Fatal("the hang-up forgotten came back")
	default:
	}
}

func TestAnOfferTheBridgeIgnoresIsDropped(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := started(t.Context(), t, 0)
		begun := time.Now()
		b.link.Offer(contracts.Event{}, time.Second)
		if waited := time.Since(begun); waited != time.Second {
			t.Fatalf("the offer waited %s, want one second", waited)
		}
	})
}
