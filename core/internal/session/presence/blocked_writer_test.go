package presence

import (
	"log/slog"
	"strconv"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/internal/supervisor"
	"github.com/Herrscherd/herrscher/core/internal/testsupport/warntest"
)

const (
	blockedGrace = 100 * time.Millisecond
	blockedBound = 3*blockedGrace + 7*fastBudget
	blockedName  = "blocked"
	stuckStartup = "stuck-startup"
)

func endings() map[string]func(*rig) {
	return map[string]func(*rig){
		"retire":   func(r *rig) { r.retire(blockedName) },
		"StopLive": func(r *rig) { r.StopLive() },
		"Close":    func(r *rig) { r.Close() },
	}
}

func openUnreachable(t *testing.T, r *rig) {
	t.Helper()
	r.records.furnish = func(string) *testRoom { return unreachableRoom(errUnreachable) }
	openAll(t, r, blockedName)
	synctest.Wait()
}

func TestAnEndingWaitsForTheUnreachableWarningToBeWritten(t *testing.T) {
	for title, end := range endings() {
		t.Run(title, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				writer := warntest.NewGate(errUnreachable.Error())
				t.Cleanup(writer.Open)
				r := newRig(t, within(time.Minute), warnedWithin(time.Minute), warningTo(writer))
				openUnreachable(t, r)
				writer.AwaitWrite(t)

				returned := warntest.Background(func() { end(r) })
				synctest.Wait()
				if isClosed(returned) {
					t.Fatal("returned before the warning of the unreachable session was written")
				}

				writer.Open()
				<-returned
				if out := writer.Out.String(); !strings.Contains(out, errUnreachable.Error()) {
					t.Fatalf("returned without the warning of the unreachable session: %q", out)
				}
			})
		})
	}
}

type blockedWarning struct {
	endings []string
	marker  string
	start   func(t *testing.T, r *rig)
	written func(r *rig) string
}

func blockedWarnings() map[string]blockedWarning {
	return map[string]blockedWarning{
		"unreachable session": {
			endings: []string{"retire", "StopLive", "Close"},
			marker:  blockedName,
			start:   openUnreachable,
		},
		"bridge that does not stop": {
			endings: []string{"retire"},
			marker:  blockedName,
			start: func(t *testing.T, r *rig) {
				t.Helper()
				openAll(t, r, blockedName)
				stuck := make(chan struct{})
				t.Cleanup(func() { close(stuck) })
				r.bridges.stop = func(string) error {
					<-stuck
					return nil
				}
			},
			written: func(r *rig) string { return sessionOverrunText(r, blockedName) },
		},
		"refused start": {
			endings: []string{"retire", "StopLive", "Close"},
			marker:  blockedName,
			start: func(t *testing.T, r *rig) {
				t.Helper()
				mustPut(r.records, blockedName)
				r.bridges.start = func(supervisor.Session, time.Duration) error { return errBridgeRefusedStart }
				go func() { obs.LogCleanup(r.openBridgedAndAwait(t.Context(), blockedName)) }()
				synctest.Wait()
			},
		},
		"startup that ignores its end": {
			endings: []string{"Close"},
			marker:  stuckStartup,
			start: func(t *testing.T, r *rig) {
				t.Helper()
				openUnreachable(t, r)
				r.trackStartup(startupRun{name: stuckStartup, cancel: func() {}, done: make(chan struct{})})
			},
			written: func(r *rig) string { return sessionOverrunText(r, stuckStartup) },
		},
	}
}

func TestABlockedWarningWriterDoesNotHoldAnEndingPastItsBudget(t *testing.T) {
	for title, blocked := range blockedWarnings() {
		for _, ending := range blocked.endings {
			t.Run(title+"/"+ending, func(t *testing.T) {
				synctest.Test(t, func(t *testing.T) { endBehindABlockedWriter(t, blocked, endings()[ending]) })
			})
		}
	}
}

func endBehindABlockedWriter(t *testing.T, blocked blockedWarning, end func(*rig)) {
	t.Helper()
	logs := warntest.CaptureDefaultLog(t)
	writer := warntest.NewGate(blocked.marker)
	t.Cleanup(writer.Open)
	r := newRig(t, within(blockedGrace), warnedWithin(fastBudget), warningTo(writer), func(setup *rigSetup) { setup.Log = slog.Default() })
	blocked.start(t, r)

	started := time.Now()
	end(r)
	if elapsed := time.Since(started); elapsed > blockedBound {
		t.Fatalf("a blocked warning writer held the ending for %v, past its worst case of %v", elapsed, blockedBound)
	}

	writer.Open()
	awaitWarningsQuiet(t, r.Keeper)
	if blocked.written != nil {
		if want := blocked.written(r); !strings.Contains(writer.Out.String(), want) {
			t.Fatalf("the warning never reached its writer once unblocked: want %q in %q", want, writer.Out.String())
		}
		return
	}
	r.needs.Sink.Close()
	synctest.Wait()
	if lost := announcedLost(t, r, writer.Out.String(), logs.String()); lost != 1 {
		t.Fatalf("%d lost warnings were announced on the output %q and in the logs %q, want the one overrun announced once", lost, writer.Out.String(), logs.String())
	}
	assertOnlyTheCountIsLogged(t, r, logs.String())
}

func announcedLost(t *testing.T, r *rig, out, logs string) int {
	t.Helper()
	total := 0
	for lost := 1; lost <= strings.Count(out, "\n"); lost++ {
		total += lost * strings.Count(out, lostWarningsText(r, lost)+"\n")
	}
	for _, line := range warntest.NotConfirmedLines(logs) {
		lost, err := strconv.Atoi(warntest.Field(line, "lost"))
		if err != nil {
			t.Fatalf("the lost count in %q is not a number: %v", line, err)
		}
		total += lost
	}
	return total
}

func assertOnlyTheCountIsLogged(t *testing.T, r *rig, logs string) {
	t.Helper()
	stillRunning := englishWarning(r, clitext.WarnWriteStillRunning, nil)
	for line := range strings.SplitSeq(logs, "\n") {
		if strings.Contains(line, "level=WARN") && len(warntest.NotConfirmedLines(line)) == 0 && !strings.Contains(line, stillRunning) {
			t.Fatalf("a loss was logged outside the count at the close: %q", line)
		}
	}
}
