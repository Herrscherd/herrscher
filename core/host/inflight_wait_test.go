package host

import (
	"bytes"
	"context"
	"errors"
	"io"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/supervisor"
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

type gatedWarnings struct {
	marker    string
	entered   chan struct{}
	release   chan struct{}
	enterOnce sync.Once
	openOnce  sync.Once
	out       lockedBuffer
}

func newGatedWarnings(marker string) *gatedWarnings {
	return &gatedWarnings{marker: marker, entered: make(chan struct{}), release: make(chan struct{})}
}

func (g *gatedWarnings) Write(p []byte) (int, error) {
	if bytes.Contains(p, []byte(g.marker)) {
		g.enterOnce.Do(func() { close(g.entered) })
		<-g.release
	}
	return g.out.Write(p)
}

func (g *gatedWarnings) open() {
	g.openOnce.Do(func() { close(g.release) })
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
	t.Cleanup(func() {
		h.sink.Close()
		awaitSinkLog(t, h.sink)
	})
	t.Cleanup(h.stopLive)
	return h
}

func startAcceptFailure(t *testing.T, grace time.Duration, warnings io.Writer) (*hub, string) {
	t.Helper()
	name := "inflight-" + newTurnID()
	h := newInflightHub(t, name, grace, warnings)
	h.listen = brokenFirstListen()
	if err := h.goLive(t.Context(), state.Session{Person: authz.LocalPersonID, Name: name, ChannelID: "c1"}); err != nil {
		t.Fatal(err)
	}
	return h, name
}

func awaitGatedWrite(t *testing.T, warnings *gatedWarnings) {
	t.Helper()
	select {
	case <-warnings.entered:
	case <-time.After(asyncWaitGuard):
		t.Fatal("the warning was never written")
	}
}

func runInBackground(run func()) <-chan struct{} {
	returned := make(chan struct{})
	go func() {
		defer close(returned)
		run()
	}()
	return returned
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
			warnings := newGatedWarnings(errTerminalAccept.Error())
			t.Cleanup(warnings.open)
			h, name := startAcceptFailure(t, time.Minute, warnings)
			awaitGatedWrite(t, warnings)

			returned := runInBackground(func() { path.run(h, name) })
			select {
			case <-returned:
				t.Fatal("returned before the accept failure warning was written")
			case <-time.After(100 * time.Millisecond):
			}

			warnings.open()
			select {
			case <-returned:
			case <-time.After(5 * time.Second):
				t.Fatal("did not return once the accept failure warning was written")
			}
			if !strings.Contains(warnings.out.String(), errTerminalAccept.Error()) {
				t.Fatalf("returned without the accept failure warning: %q", warnings.out.String())
			}
		})
	}
}

type blockedWriterCase struct {
	name   string
	paths  []inflightPath
	bound  time.Duration
	start  func(t *testing.T, name string, grace time.Duration, warnings *gatedWarnings) *hub
	marker func(name string) string
	want   func(h *hub, name string) string
}

func blockedWriterCases(budget time.Duration) []blockedWriterCase {
	return []blockedWriterCase{
		{
			name:  "accept failure",
			paths: inflightPaths(),
			bound: blockedStopBound(budget),
			start: func(t *testing.T, name string, grace time.Duration, warnings *gatedWarnings) *hub {
				t.Helper()
				h := newInflightHub(t, name, grace, warnings, withWarnBudget(budget))
				h.listen = brokenFirstListen()
				if err := h.goLive(t.Context(), state.Session{Person: authz.LocalPersonID, Name: name, ChannelID: "c1"}); err != nil {
					t.Fatal(err)
				}
				awaitGatedWrite(t, warnings)
				return h
			},
		},
		{
			name:  "teardown overrun",
			paths: []inflightPath{{name: "goDead", run: func(h *hub, session string) { h.goDead(session) }}},
			bound: blockedStopBound(budget),
			start: func(t *testing.T, name string, grace time.Duration, warnings *gatedWarnings) *hub {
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
			start: func(t *testing.T, name string, grace time.Duration, warnings *gatedWarnings) *hub {
				t.Helper()
				h := newInflightHub(t, name, grace, warnings, withWarnBudget(budget))
				h.startBridge = func(state.Session, time.Duration) error { return errors.New("bridge refused") }
				sess := state.Session{Person: authz.LocalPersonID, Name: name, ChannelID: "c1"}
				sessionStart := runInBackground(func() { obs.LogCleanup(h.goLiveBridged(t.Context(), sess)) })
				t.Cleanup(func() {
					warnings.open()
					awaitBackground(t, sessionStart, "the refused session start did not return once its warning was written")
				})
				awaitGatedWrite(t, warnings)
				return h
			},
		},
		{
			name:  "startup ignoring cancel",
			paths: []inflightPath{{name: "closeAndRemoveSockets", run: func(h *hub, _ string) { obs.LogCleanup(h.closeAndRemoveSockets()) }}},
			bound: blockedStopBound(budget),
			start: func(t *testing.T, name string, grace time.Duration, warnings *gatedWarnings) *hub {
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
	name := "inflight-" + newTurnID()
	logs := captureDefaultLog(t)
	warnings := newGatedWarnings(blockedWriterMarker(c, name))
	t.Cleanup(warnings.open)
	h := c.start(t, name, blockedGrace, warnings)

	started := time.Now()
	returned := runInBackground(func() { path.run(h, name) })
	t.Cleanup(func() {
		warnings.open()
		awaitBackground(t, returned, "the stop path did not return once the warning writer was released")
	})
	if c.want == nil {
		awaitGatedWrite(t, warnings)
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

func assertBlockedWriterOutcome(t *testing.T, c blockedWriterCase, h *hub, name string, warnings *gatedWarnings, logs *hookedLog) {
	t.Helper()
	if c.want != nil {
		awaitGatedWrite(t, warnings)
		warnings.open()
		awaitSinkQuiet(t, h.sink)
		want := c.want(h, name)
		if !strings.Contains(warnings.out.String(), want) {
			t.Fatalf("the overrun line never reached the warnings writer once it unblocked: want %q in %q", want, warnings.out.String())
		}
		return
	}
	warnings.open()
	awaitSinkQuiet(t, h.sink)
	h.sink.Close()
	awaitHubLogs(t, h)
	if outside := warnLinesOutsideBilan(h.messages, logs.String()); len(outside) != 0 {
		t.Fatalf("a loss was logged outside the bilan: %q", outside)
	}
	dropped := droppedWarnings(h.sink)
	awaitHubLogs(t, h)
	announced := announcedLostOnOutput(h.messages, warnings.out.String(), dropped) + announcedLostTotal(t, logs.String())
	if dropped < 1 || announced != dropped {
		t.Fatalf("the sink counted %d lost warnings but announced %d on the output %q and in the logs %q, want each lost warning announced exactly once", dropped, announced, warnings.out.String(), notConfirmedLines(logs.String()))
	}
}

func announcedLostOnOutput(messages *clitext.Messages, out string, dropped int) int {
	total := 0
	for lost := 1; lost <= dropped; lost++ {
		total += lost * strings.Count(out, englishLostLine(messages)(lost)+"\n")
	}
	return total
}

func announcedLostTotal(t *testing.T, logs string) int {
	t.Helper()
	total := 0
	for _, line := range notConfirmedLines(logs) {
		lost, err := strconv.Atoi(logField(line, "lost"))
		if err != nil {
			t.Fatalf("the lost count in %q is not a number: %v", line, err)
		}
		total += lost
	}
	return total
}
