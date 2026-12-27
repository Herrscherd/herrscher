package host

import (
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/session/turn"
	"github.com/Herrscherd/herrscher/core/internal/testsupport/warntest"
	"github.com/Herrscherd/herrscher/core/internal/warnsink"
)

type frozenWriter struct {
	calls     atomic.Int32
	entered   chan struct{}
	release   chan struct{}
	enterOnce sync.Once
	openOnce  sync.Once
	out       warntest.Buffer
}

func newFrozenWriter() *frozenWriter {
	return &frozenWriter{entered: make(chan struct{}), release: make(chan struct{})}
}

func (f *frozenWriter) Write(p []byte) (int, error) {
	f.calls.Add(1)
	f.enterOnce.Do(func() {
		close(f.entered)
		<-f.release
	})
	return f.out.Write(p)
}

func (f *frozenWriter) unblock() {
	f.openOnce.Do(func() { close(f.release) })
}

func TestNoWarningWriteStartsAfterStopReturns(t *testing.T) {
	name := "stderr-" + turn.NewID()
	writer := newFrozenWriter()
	t.Cleanup(writer.unblock)
	h := newInflightHub(t, name, 2*time.Second, writer)
	h.warnSessionOverrun(name)
	warntest.Await(t, writer.entered, "the first overrun line never reached the warnings writer")
	h.warnSessionOverrun(name)
	if err := h.closeAndRemoveSockets(); err != nil {
		t.Fatal(err)
	}
	writer.unblock()
	h.closeWarnings()
	h.warnSessionOverrun(name)
	if got := writer.calls.Load(); got != 1 {
		t.Fatalf("the warnings writer was written %d times, want 1: the queued line and the late one must never start a write once Stop returned", got)
	}
}

func TestSessionOverrunGoesThroughTheWarningSink(t *testing.T) {
	var warnings warntest.Buffer
	h := testHub(t, &hub{messages: clitext.NewMessages(), warnings: &warnings, teardownGrace: time.Second, live: make(map[string]liveSession)})
	h.warnSessionOverrun("ordered")
	awaitSinkQuiet(t, h.sink)
	if !strings.Contains(warnings.String(), `"ordered"`) {
		t.Fatalf("the session overrun did not reach the warning sink: %q", warnings.String())
	}
}

func TestSessionOverrunDoesNotNeedTheLifecycleLock(t *testing.T) {
	var warnings warntest.Buffer
	h := testHub(t, &hub{messages: clitext.NewMessages(), warnings: &warnings, teardownGrace: time.Second, live: make(map[string]liveSession)})
	h.lifecycle.Lock()
	done := warntest.Background(func() { h.warnSessionOverrun("held") })
	warntest.Await(t, done, "the session overrun waited for the lifecycle lock held by its caller")
	h.lifecycle.Unlock()
	awaitSinkQuiet(t, h.sink)
	if !strings.Contains(warnings.String(), `"held"`) {
		t.Fatalf("the session overrun was not written while the lifecycle was held: %q", warnings.String())
	}
}

func TestSessionOverrunBehindAFrozenSinkIsCountedNotWritten(t *testing.T) {
	writer := warntest.NewGate("frozen")
	t.Cleanup(writer.Open)
	h := testHub(t, &hub{messages: clitext.NewMessages(), warnings: writer, teardownGrace: time.Second, live: make(map[string]liveSession)})
	if _, err := h.warnings.Write([]byte("frozen\n")); !errors.Is(err, warnsink.ErrLate) {
		t.Fatalf("write returned %v, want warnsink.ErrLate", err)
	}
	writer.AwaitWrite(t)
	h.warnSessionOverrun("late")
	writer.Open()
	awaitWarning(t, &writer.Out, "frozen\n")
	h.sink.Close()
	if lost := englishLostLine(h.messages)(1) + "\n"; !strings.Contains(writer.Out.String(), lost) {
		t.Fatalf("output = %q, want the lost overrun counted by %q", writer.Out.String(), lost)
	}
	if strings.Contains(writer.Out.String(), `"late"`) {
		t.Fatalf("an overrun counted as lost reached the output after the writer unblocked: %q", writer.Out.String())
	}
}
