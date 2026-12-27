//go:build !windows

package host

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/checkpoint/rewind"
	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/internal/session/turn"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/testsupport/warntest"
	"github.com/Herrscherd/herrscher/core/internal/transcripts"
)

func makeBlockingTranscript(t *testing.T, h *hub, name string) string {
	t.Helper()
	path := transcripts.Path(h.partDir, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Mkfifo(path, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func releaseBlockedTranscript(path string) {
	go func() {
		reader, err := os.Open(path)
		if err != nil {
			obs.LogCleanup(err)
			return
		}
		_, copyErr := io.Copy(io.Discard, reader)
		obs.LogCleanup(copyErr)
		obs.LogCleanup(reader.Close())
	}()
}

func unblockTranscript(path string) {
	writer, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		obs.LogCleanup(err)
		return
	}
	obs.LogCleanup(writer.Close())
}

func startBlockedTranscriptWrite(t *testing.T, h *hub, name string) <-chan struct{} {
	t.Helper()
	sink := h.liveSink(state.Session{Person: authz.LocalPersonID, Name: name, ChannelID: "c1"})
	written := make(chan struct{})
	go func() {
		defer close(written)
		obs.LogCleanup(sink.Transcript(transcripts.Entry{Role: "user", Text: "dernière écriture"}))
	}()
	awaitPersistWriteInFlight(t, h)
	return written
}

func TestStopWaitsForAPersistentWriteInFlight(t *testing.T) {
	name := "persist-" + turn.NewID()
	h := newInflightHub(t, name, time.Minute, io.Discard)
	path := makeBlockingTranscript(t, h, name)
	written := startBlockedTranscriptWrite(t, h, name)
	releaseTimer := time.AfterFunc(time.Second, func() { releaseBlockedTranscript(path) })
	t.Cleanup(func() {
		releaseTimer.Stop()
		unblockTranscript(path)
	})

	h.presence.StopLive()

	select {
	case <-written:
	case <-time.After(300 * time.Millisecond):
		t.Fatal("StopLive returned while the transcript write was still in flight: the last entry is lost")
	}
}

func TestPersistWriteInFlightIsAwaitedByEveryStopPath(t *testing.T) {
	stops := []struct {
		name string
		stop func(h *hub, name string)
	}{
		{name: "StopLive", stop: func(h *hub, _ string) { h.presence.StopLive() }},
		{name: "closeAndRemoveSockets", stop: func(h *hub, _ string) { obs.LogCleanup(h.closeAndRemoveSockets()) }},
		{name: "the session leaves then StopLive", stop: func(h *hub, name string) {
			_, err := h.st.RemoveSession(name)
			obs.LogCleanup(err)
			h.presence.Reconcile(context.Background())
			h.presence.StopLive()
		}},
	}
	for _, c := range stops {
		t.Run(c.name, func(t *testing.T) {
			name := "persist-" + turn.NewID()
			h := newInflightHub(t, name, time.Minute, io.Discard)
			path := makeBlockingTranscript(t, h, name)
			written := startBlockedTranscriptWrite(t, h, name)
			releaseTimer := time.AfterFunc(time.Second, func() { releaseBlockedTranscript(path) })
			t.Cleanup(func() {
				releaseTimer.Stop()
				unblockTranscript(path)
			})

			c.stop(h, name)

			select {
			case <-written:
			case <-time.After(300 * time.Millisecond):
				t.Fatal("the stop returned while the transcript write was still in flight: the last entry is lost")
			}
		})
	}
}

func TestStopStaysBoundedWhenAPersistentWriteNeverEnds(t *testing.T) {
	name := "persist-" + turn.NewID()
	warnings := &warntest.Buffer{}
	h := newInflightHub(t, name, time.Minute, warnings)
	path := makeBlockingTranscript(t, h, name)
	startBlockedTranscriptWrite(t, h, name)
	t.Cleanup(func() { unblockTranscript(path) })

	started := time.Now()
	returned := warntest.Background(h.presence.StopLive)
	select {
	case <-returned:
	case <-time.After(persistWriteGrace + 10*time.Second):
		t.Fatal("StopLive never returned while a persistent write never ended")
	}
	if elapsed := time.Since(started); elapsed > persistWriteGrace+5*time.Second {
		t.Fatalf("StopLive took %v with a stuck persistent write, want about %v", elapsed, persistWriteGrace)
	}
	if !strings.Contains(warnings.String(), persistOverrunText(h)) {
		t.Fatalf("StopLive went on without warning about the stuck write: %q", warnings.String())
	}
}

func TestStopAndSocketCloseShareOnePersistBudget(t *testing.T) {
	name := "persist-" + turn.NewID()
	warnings := &warntest.Buffer{}
	h := newInflightHub(t, name, time.Minute, warnings)
	path := makeBlockingTranscript(t, h, name)
	startBlockedTranscriptWrite(t, h, name)
	t.Cleanup(func() { unblockTranscript(path) })

	started := time.Now()
	h.presence.StopLive()
	obs.LogCleanup(h.closeAndRemoveSockets())
	if elapsed := time.Since(started); elapsed >= persistWriteGrace+time.Second {
		t.Fatalf("stop then socket close took %v with a stuck write: the persist budget was spent twice, want about %v", elapsed, persistWriteGrace)
	}
	if got := strings.Count(warnings.String(), persistOverrunText(h)); got != 1 {
		t.Fatalf("the persist overrun was announced %d times, want exactly once: %q", got, warnings.String())
	}
}

type blockingCheckpoints struct {
	entered     chan struct{}
	release     chan struct{}
	enterOnce   sync.Once
	releaseOnce sync.Once
}

func newBlockingCheckpoints() *blockingCheckpoints {
	return &blockingCheckpoints{entered: make(chan struct{}), release: make(chan struct{})}
}

func (b *blockingCheckpoints) Take(context.Context, rewind.Session, string, string) error {
	b.enterOnce.Do(func() { close(b.entered) })
	<-b.release
	return nil
}

func (b *blockingCheckpoints) unblock() {
	b.releaseOnce.Do(func() { close(b.release) })
}

func TestStopWaitsForACheckpointInFlight(t *testing.T) {
	name := "persist-" + turn.NewID()
	h := newInflightHub(t, name, time.Minute, io.Discard)
	taking := newBlockingCheckpoints()
	h.checkpoints = taking
	t.Cleanup(taking.unblock)
	sess := state.Session{Person: authz.LocalPersonID, Name: name, Incarnation: "inc_test", ChannelID: "c1", Worktree: t.TempDir()}
	taken := warntest.Background(func() { h.takeCheckpoint(t.Context(), sess, "turn-1", "texte") })
	select {
	case <-taking.entered:
	case <-time.After(5 * time.Second):
		t.Fatal("the checkpoint was never taken")
	}
	releaseTimer := time.AfterFunc(time.Second, taking.unblock)
	t.Cleanup(func() { releaseTimer.Stop() })

	h.presence.StopLive()

	select {
	case <-taken:
	case <-time.After(300 * time.Millisecond):
		t.Fatal("StopLive returned while the checkpoint was still being taken")
	}
}

func TestWriteStartedAfterThePersistDeadlineIsAnnounced(t *testing.T) {
	name := "persist-" + turn.NewID()
	warnings := &warntest.Buffer{}
	h := newInflightHub(t, name, time.Minute, warnings)
	h.presence.StopLive()
	h.sessions.persists.Stop()
	if err := os.MkdirAll(filepath.Dir(transcripts.Path(h.partDir, name)), 0o700); err != nil {
		t.Fatal(err)
	}

	for range 2 {
		if err := h.trail.Write(name, transcripts.Entry{Role: "user", Text: "tardive"}); err != nil {
			t.Fatal(err)
		}
	}

	if got := strings.Count(warnings.String(), persistOverrunText(h)); got != 1 {
		t.Fatalf("a write started after the deadline was announced %d times, want exactly once: %q", got, warnings.String())
	}
	landed := transcripts.Read(discardLogger(), transcripts.Path(h.partDir, name), 10)
	if len(landed) != 2 {
		t.Fatalf("the writes started after the deadline left %d entries in the transcript, want 2: they are performed, not cut", len(landed))
	}
}

func awaitPersistWriteInFlight(t *testing.T, h *hub) {
	t.Helper()
	awaitSignal(t, pollEvery(t, time.Millisecond), "the write enters the persist group: its caller is wired to the write tracker", func() bool {
		return h.sessions.persists.Pending() > 0
	})
}

func newInflightHub(t *testing.T, name string, grace time.Duration, warnings io.Writer, opts ...hubOption) *hub {
	t.Helper()
	layout := isolatedRuntimeDir(t)
	st := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: name, ChannelID: "c1"}, nil); err != nil {
		t.Fatal(err)
	}
	sessions := newSessionTable(clitext.NewMessages(), nil, nil)
	h := newHub(st, &stubBridges{}, nil, t.TempDir(), nil, nil, testApprovals(t), sessions, config.PluginWritesAllow, append([]hubOption{withWarnings(warnings), withTeardownGrace(grace)}, opts...)...)
	h.runtime = layout
	t.Cleanup(h.sink.Close)
	t.Cleanup(h.presence.StopLive)
	return h
}
