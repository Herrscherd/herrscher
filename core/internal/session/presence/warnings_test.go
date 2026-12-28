package presence

import (
	"errors"
	"io"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/testsupport/warntest"
	"github.com/Herrscherd/herrscher/core/internal/warnsink"
)

func englishWarning(r *rig, key clitext.Key, params clitext.Params) string {
	return r.needs.Messages.For(i18n.English).Text(key, params)
}

func keeperOverrunText(r *rig) string {
	return englishWarning(r, clitext.WarnHubTeardownOverrun, clitext.Params{clitext.ParamGrace: r.needs.Grace.String()})
}

func sessionOverrunText(r *rig, name string) string {
	params := clitext.Params{clitext.ParamName: name, clitext.ParamGrace: r.needs.Grace.String()}
	return englishWarning(r, clitext.WarnSessionTeardownOverrun, params)
}

func lostWarningsText(r *rig, lost int) string {
	return englishWarning(r, clitext.WarnWarningsDropped, clitext.Params{clitext.ParamCount: lost})
}

func TestDeferredWarningsKeepTheOrderOfTheLockHolders(t *testing.T) {
	gate := warntest.NewGate("blocker")
	t.Cleanup(gate.Open)
	r := newRig(t, warningTo(gate), warnedWithin(fastBudget))
	if _, err := io.WriteString(r.needs.Sink, "blocker\n"); !errors.Is(err, warnsink.ErrLate) {
		t.Fatalf("write returned %v, want warnsink.ErrLate", err)
	}

	r.lifecycle.Lock()
	r.deferWarning("first")
	r.needs.Sink.Enqueue([]byte("after the deferral\n"))
	second := warntest.Background(func() {
		r.lifecycle.Lock()
		r.deferWarning("second")
		r.releaseLifecycle()
	})
	r.releaseLifecycle()
	gate.Open()
	awaitDone(t, second, "the second holder of the lifecycle never released it")
	awaitWarningsQuiet(t, r.Keeper)

	got := gate.Out.String()
	first, next, last := strings.Index(got, "first"), strings.Index(got, "after the deferral"), strings.Index(got, "second")
	if first < 0 || first > next || next > last {
		t.Fatalf("the warning deferred under the lock came out after a later one:\n%s", got)
	}
}

func TestReleaseLifecycleSharesOneBudgetAcrossDeferredWarnings(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const deferred = 20
		gate := warntest.NewGate("frozen")
		t.Cleanup(gate.Open)
		r := newRig(t, warningTo(gate), warnedWithin(fastBudget))
		r.needs.Sink.Enqueue([]byte("frozen\n"))
		gate.AwaitWrite(t)

		r.lifecycle.Lock()
		for range deferred {
			r.deferWarning("stalled")
		}
		started := time.Now()
		r.releaseLifecycle()
		if elapsed := time.Since(started); elapsed != fastBudget {
			t.Fatalf("releasing %d warnings behind a frozen writer took %v, want one shared budget of %v", deferred, elapsed, fastBudget)
		}
	})
}

func TestTheKeeperOverrunIsAnnouncedOnce(t *testing.T) {
	var warnings warntest.Buffer
	r := newRig(t, warningTo(&warnings))

	r.warnKeeperOverrun()
	r.warnKeeperOverrun()
	awaitWarningsQuiet(t, r.Keeper)

	if got := strings.Count(warnings.String(), keeperOverrunText(r)); got != 1 {
		t.Fatalf("the overrun was announced %d times, want exactly once: %q", got, warnings.String())
	}
}

func TestACommandOverrunIsNotAKeeperOverrun(t *testing.T) {
	var warnings warntest.Buffer
	r := newRig(t, warningTo(&warnings))

	r.WarnCommandOverrun(rigGrace)
	awaitWarningsQuiet(t, r.Keeper)

	want := englishWarning(r, clitext.WarnCommandHandlerOverrun, clitext.Params{clitext.ParamGrace: rigGrace.String()}) + "\n"
	if got := warnings.String(); got != want {
		t.Fatalf("warnings = %q, want only the stuck command: %q", got, want)
	}
}

func TestSessionOverrunDoesNotNeedTheLifecycleLock(t *testing.T) {
	var warnings warntest.Buffer
	r := newRig(t, warningTo(&warnings))
	r.lifecycle.Lock()
	done := warntest.Background(func() { r.warnSessionOverrun("held") })
	awaitDone(t, done, "the session overrun waited for the lifecycle lock held by its caller")
	r.lifecycle.Unlock()
	awaitWarningsQuiet(t, r.Keeper)
	if want := sessionOverrunText(r, "held") + "\n"; warnings.String() != want {
		t.Fatalf("warnings = %q, want %q", warnings.String(), want)
	}
}

func TestSessionOverrunBehindAFrozenSinkIsCountedNotWritten(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newStalledRig(t)
		r.warnSessionOverrun("late")
		r.writer.Open()
		synctest.Wait()
		r.needs.Sink.Close()

		out := r.writer.Out.String()
		if lost := lostWarningsText(r.rig, 1) + "\n"; !strings.Contains(out, lost) {
			t.Fatalf("output = %q, want the lost overrun counted by %q", out, lost)
		}
		if strings.Contains(out, sessionOverrunText(r.rig, "late")) {
			t.Fatalf("an overrun counted as lost reached the output after the writer unblocked: %q", out)
		}
	})
}

type countingWriter struct {
	writer io.Writer
	writes atomic.Int32
}

func (c *countingWriter) Write(line []byte) (int, error) {
	c.writes.Add(1)
	return c.writer.Write(line)
}

func TestNoWarningWriteStartsAfterClose(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		gate := warntest.NewGate("before")
		t.Cleanup(gate.Open)
		writer := &countingWriter{writer: gate}
		r := newRig(t, warningTo(writer))
		r.warnSessionOverrun("before")
		r.warnSessionOverrun("queued")

		r.Close()
		gate.Open()
		r.warnSessionOverrun("after")
		synctest.Wait()

		if got := writer.writes.Load(); got != 1 {
			t.Fatalf("the warnings writer was written %d times, want 1: neither the queued line nor the late one may start a write once closed", got)
		}
	})
}
