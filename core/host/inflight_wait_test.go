package host

import (
	"context"
	"errors"
	"io"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/internal/session/turn"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/supervisor"
	"github.com/Herrscherd/herrscher/core/internal/testsupport/warntest"
)

type inflightPath struct {
	name string
	run  func(h *hub, session string)
}

func inflightPaths() []inflightPath {
	return []inflightPath{
		{name: "goDead", run: func(h *hub, session string) { h.goDead(session) }},
		{name: "stopLive", run: func(h *hub, _ string) { h.stopLive() }},
		{name: "closeAndRemoveSockets", run: func(h *hub, _ string) { obs.LogCleanup(h.closeAndRemoveSockets()) }},
	}
}

func newInflightHub(t *testing.T, name string, grace time.Duration, warnings io.Writer, opts ...hubOption) *hub {
	t.Helper()
	layout := isolatedRuntimeDir(t)
	st := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: name, ChannelID: "c1"}, nil); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	t.Cleanup(cancel)
	sup := supervisor.NewSupervisor(ctx, filepath.Join(t.TempDir(), "no-such-bridge"), layout, nil)
	owner := clitext.NewMessages()
	h := newHub(st, sup, nil, t.TempDir(), nil, nil, testApprovals(t), newSessionTable(owner, nil, nil), config.PluginWritesAllow, append([]hubOption{withWarnings(warnings)}, opts...)...)
	h.runtime = layout
	h.teardownGrace = grace
	t.Cleanup(h.sink.Close)
	t.Cleanup(h.stopLive)
	return h
}

func startAcceptFailure(t *testing.T, grace time.Duration, warnings io.Writer) (*hub, string) {
	t.Helper()
	name := "inflight-" + turn.NewID()
	h := newInflightHub(t, name, grace, warnings)
	h.listen = brokenFirstListen()
	if err := h.goLive(t.Context(), state.Session{Person: authz.LocalPersonID, Name: name, ChannelID: "c1"}); err != nil {
		t.Fatal(err)
	}
	return h, name
}

func hubOverrunText(h *hub, _ string) string {
	return clitext.NewMessages().For(h.textLanguage()()).Text(clitext.WarnHubTeardownOverrun, map[string]any{clitext.ParamGrace: h.teardownGrace.String()})
}

func commandOverrunText(h *hub, budget time.Duration) string {
	return clitext.NewMessages().For(h.textLanguage()()).Text(clitext.WarnCommandHandlerOverrun, map[string]any{clitext.ParamGrace: budget.String()})
}

func sessionOverrunText(h *hub, name string) string {
	return clitext.NewMessages().For(h.sessionLanguageSource(name)()).Text(clitext.WarnSessionTeardownOverrun, map[string]any{clitext.ParamName: name, clitext.ParamGrace: h.teardownGrace.String()})
}

func stuckStartupMarker(string) string {
	return stuckStartupName
}

func stuckStartupOverrunText(h *hub, _ string) string {
	return sessionOverrunText(h, stuckStartupName)
}

func TestStopWaitsForTheAcceptFailureWarningToBeWritten(t *testing.T) {
	for _, path := range inflightPaths() {
		t.Run(path.name, func(t *testing.T) {
			warnings := warntest.NewGate(errTerminalAccept.Error())
			t.Cleanup(warnings.Open)
			h, name := startAcceptFailure(t, time.Minute, warnings)
			warnings.AwaitWrite(t)

			returned := warntest.Background(func() { path.run(h, name) })
			select {
			case <-returned:
				t.Fatal("returned before the accept failure warning was written")
			case <-time.After(100 * time.Millisecond):
			}

			warnings.Open()
			select {
			case <-returned:
			case <-time.After(5 * time.Second):
				t.Fatal("did not return once the accept failure warning was written")
			}
			if !strings.Contains(warnings.Out.String(), errTerminalAccept.Error()) {
				t.Fatalf("returned without the accept failure warning: %q", warnings.Out.String())
			}
		})
	}
}

type blockedWriterCase struct {
	name   string
	paths  []inflightPath
	bound  time.Duration
	start  func(t *testing.T, name string, grace time.Duration, warnings *warntest.Gate) *hub
	marker func(name string) string
	want   func(h *hub, name string) string
}

func blockedWriterCases(budget time.Duration) []blockedWriterCase {
	return []blockedWriterCase{
		{
			name:  "accept failure",
			paths: inflightPaths(),
			bound: blockedStopBound(budget),
			start: func(t *testing.T, name string, grace time.Duration, warnings *warntest.Gate) *hub {
				t.Helper()
				h := newInflightHub(t, name, grace, warnings, withWarnBudget(budget))
				h.listen = brokenFirstListen()
				if err := h.goLive(t.Context(), state.Session{Person: authz.LocalPersonID, Name: name, ChannelID: "c1"}); err != nil {
					t.Fatal(err)
				}
				warnings.AwaitWrite(t)
				return h
			},
		},
		{
			name:  "teardown overrun",
			paths: []inflightPath{{name: "goDead", run: func(h *hub, session string) { h.goDead(session) }}},
			bound: blockedStopBound(budget),
			start: func(t *testing.T, name string, grace time.Duration, warnings *warntest.Gate) *hub {
				t.Helper()
				h := newInflightHub(t, name, grace, warnings, withWarnBudget(budget))
				if err := h.goLive(t.Context(), state.Session{Person: authz.LocalPersonID, Name: name, ChannelID: "c1"}); err != nil {
					t.Fatal(err)
				}
				release := make(chan struct{})
				t.Cleanup(func() { close(release) })
				h.stopBridge = func(string) error {
					<-release
					return nil
				}
				return h
			},
			want: sessionOverrunText,
		},
		{
			name:  "session start",
			paths: inflightPaths(),
			bound: blockedStopBound(budget),
			start: func(t *testing.T, name string, grace time.Duration, warnings *warntest.Gate) *hub {
				t.Helper()
				h := newInflightHub(t, name, grace, warnings, withWarnBudget(budget))
				h.startBridge = func(state.Session, time.Duration) error { return errors.New("bridge refused") }
				sess := state.Session{Person: authz.LocalPersonID, Name: name, ChannelID: "c1"}
				sessionStart := warntest.Background(func() { obs.LogCleanup(h.goLiveBridged(t.Context(), sess)) })
				t.Cleanup(func() {
					warnings.Open()
					warntest.Await(t, sessionStart, "the refused session start did not return once its warning was written")
				})
				warnings.AwaitWrite(t)
				return h
			},
		},
		{
			name:  "startup ignoring cancel",
			paths: []inflightPath{{name: "closeAndRemoveSockets", run: func(h *hub, _ string) { obs.LogCleanup(h.closeAndRemoveSockets()) }}},
			bound: blockedStopBound(budget),
			start: func(t *testing.T, name string, grace time.Duration, warnings *warntest.Gate) *hub {
				t.Helper()
				h := newInflightHub(t, name, grace, warnings, withWarnBudget(budget))
				h.listen = brokenFirstListen()
				if err := h.goLive(t.Context(), state.Session{Person: authz.LocalPersonID, Name: name, ChannelID: "c1"}); err != nil {
					t.Fatal(err)
				}
				h.trackStartup(startupRun{name: stuckStartupName, cancel: func() {}, done: make(chan struct{})})
				return h
			},
			marker: stuckStartupMarker,
			want:   stuckStartupOverrunText,
		},
	}
}

const (
	blockedGrace      = 100 * time.Millisecond
	blockedStopMargin = 250 * time.Millisecond
	stuckStartupName  = "stuck"
)

const fastWarningBudget = 25 * time.Millisecond

func blockedStopBound(budget time.Duration) time.Duration {
	return 3*blockedGrace + 7*budget + blockedStopMargin
}

func TestBlockedWarningWriterDoesNotHoldStopPastTheBudget(t *testing.T) {
	for _, c := range blockedWriterCases(fastWarningBudget) {
		for _, path := range c.paths {
			t.Run(c.name+"/"+path.name, func(t *testing.T) {
				runBlockedWriterCase(t, c, path)
			})
		}
	}
}

func runBlockedWriterCase(t *testing.T, c blockedWriterCase, path inflightPath) {
	t.Helper()
	name := "inflight-" + turn.NewID()
	logs := warntest.CaptureDefaultLog(t)
	warnings := warntest.NewGate(blockedWriterMarker(c, name))
	t.Cleanup(warnings.Open)
	h := c.start(t, name, blockedGrace, warnings)

	started := time.Now()
	returned := warntest.Background(func() { path.run(h, name) })
	t.Cleanup(func() {
		warnings.Open()
		warntest.Await(t, returned, "the stop path did not return once the warning writer was released")
	})
	if c.want == nil {
		warnings.AwaitWrite(t)
	}
	select {
	case <-returned:
	case <-time.After(c.bound):
	}
	if elapsed := time.Since(started); elapsed > c.bound {
		t.Fatalf("a blocked warning writer held the stop for %v, past its worst case of %v", elapsed.Round(time.Millisecond), c.bound)
	}

	assertBlockedWriterOutcome(t, c, h, name, warnings, logs)
}

func blockedWriterMarker(c blockedWriterCase, name string) string {
	if c.marker != nil {
		return c.marker(name)
	}
	return name
}

func assertBlockedWriterOutcome(t *testing.T, c blockedWriterCase, h *hub, name string, warnings *warntest.Gate, logs *warntest.Log) {
	t.Helper()
	if c.want != nil {
		warnings.AwaitWrite(t)
		warnings.Open()
		awaitSinkQuiet(t, h.sink)
		want := c.want(h, name)
		if !strings.Contains(warnings.Out.String(), want) {
			t.Fatalf("the overrun line never reached the warnings writer once it unblocked: want %q in %q", want, warnings.Out.String())
		}
		return
	}
	warnings.Open()
	awaitSinkQuiet(t, h.sink)
	h.sink.Close()
	announced := func() int {
		return announcedLostOnOutput(h.messages, warnings.Out.String()) + announcedLostTotal(t, logs.String())
	}
	waitUntil(t, "the lost warning to be announced", func() bool { return announced() > 0 })
	if got := announced(); got != 1 {
		t.Fatalf("%d lost warnings were announced on the output %q and in the logs %q, want the one overrun announced once", got, warnings.Out.String(), warntest.NotConfirmedLines(logs.String()))
	}
	if outside := warnLinesOutsideBilan(h.messages, logs.String()); len(outside) != 0 {
		t.Fatalf("a loss was logged outside the count at Close: %q", outside)
	}
}

func announcedLostOnOutput(messages *clitext.Messages, out string) int {
	total := 0
	for lost := 1; lost <= strings.Count(out, "\n"); lost++ {
		total += lost * strings.Count(out, englishLostLine(messages)(lost)+"\n")
	}
	return total
}

func announcedLostTotal(t *testing.T, logs string) int {
	t.Helper()
	total := 0
	for _, line := range warntest.NotConfirmedLines(logs) {
		lost, err := strconv.Atoi(warntest.Field(line, "lost"))
		if err != nil {
			t.Fatalf("the lost count in %q is not a number: %v", line, err)
		}
		total += lost
	}
	return total
}
