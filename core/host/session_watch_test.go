package host

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/protocol"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/eventjournal"
	"github.com/Herrscherd/herrscher/core/internal/eventsocket"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/supervisor"
	"github.com/Herrscherd/herrscher/core/internal/testsupport/framestest"
	"github.com/Herrscherd/herrscher/core/internal/transcripts"
)

const journalTestBase = 1000

func testEventSocket() *eventsocket.Socket {
	return eventsocket.New(eventjournal.New(time.Now()), time.Now)
}

func sessionVerbs(t *testing.T, verbs map[string]func() error) *cli.Registry {
	t.Helper()
	reg := cli.NewRegistry(clitext.NewMessages())
	var leaves []contracts.Command
	for verb, change := range verbs {
		leaves = append(leaves, contracts.Leaf(mustName(t, verb), contracts.EffectWrite, func(context.Context, contracts.Input) (contracts.Result, error) {
			return contracts.Result{}, change()
		}).Help(clitext.CmdParamHealthDeep))
	}
	mountTestFamily(t, reg, "session", leaves...)
	return reg
}

func TestDispatchAnnouncesARenameAndAClose(t *testing.T) {
	st := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	for _, name := range []string{"old", "gone"} {
		if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: name, ChannelID: "c-" + name}, nil); err != nil {
			t.Fatal(err)
		}
	}
	sup := supervisor.NewSupervisor(t.Context(), "/nonexistent/herrscher", testRuntime(t), nil)
	partDir := t.TempDir()
	hdl := newManagerHandler(t.Context(), clitext.NewMessages(), Deps{}, Options{DefaultCmd: "banyan"}, partDir, st, sup, stoppingWorktrees{}, agent.NewStore(t.TempDir()), nil, nil, transcripts.NewCache(discardLogger()))
	reg := sessionVerbs(t, map[string]func() error{"touch": func() error { return nil }})
	lifecycle, err := hdl.SessionLifecycleCommands()
	if err != nil {
		t.Fatal(err)
	}
	if err := mountSessionFamily(reg, lifecycle...); err != nil {
		t.Fatal(err)
	}
	mountSessionSettingsForTest(t, reg, st, hdl)
	h := newHub(st, sup, nil, partDir, reg, nil, testApprovals(t), newSessionTable(clitext.NewMessages(), nil, nil), config.PluginWritesAllow)
	sup.SetFailureSink(func(state.Session, supervisor.Stage, error) {})
	h.runtime = isolatedRuntimeDir(t)
	t.Cleanup(h.stopLive)
	events := eventsocket.New(h.eventJournal(), time.Now)
	defer events.Close()
	h.eventPublisher = events.Publish
	dispatch := func(args ...string) {
		t.Helper()
		if _, err := h.Dispatch(WithLocalOperator(t.Context()), args); err != nil {
			t.Fatalf("%v: %v", args, err)
		}
	}
	dispatch("session", "touch")
	events.Publish("old", contracts.Event{T: eventwire.EventHuman, Text: "q"})
	dispatch("session", "rename", "--name", "old", "--to", "new")
	dispatch("session", "archive", "--name", "gone")
	journal := h.eventJournal()
	renamed := journal.CatchUp(protocol.EventCursor{Session: "new"}, journal.Current())
	if !framestest.Same(renamed, "human:q", "caught_up:running") {
		t.Fatalf("the renamed session must keep its events, got %v", framestest.Texts(renamed))
	}
	notice := journal.CatchUp(protocol.EventCursor{Session: "old"}, journal.Current())
	if !framestest.Same(notice[:1], eventwire.EventClosed+":new"+eventwire.ClosedRenamed) || len(notice) != 2 {
		t.Fatalf("a watcher of the old name must be told the new one, got %+v", notice)
	}
	closed := journal.CatchUp(protocol.EventCursor{Session: "gone"}, journal.Current())
	if !framestest.Same(closed[:1], eventwire.EventClosed+":") || len(closed) != 2 {
		t.Fatalf("an archived session must be announced closed, got %+v", closed)
	}
}

func TestSessionWatchVerbRefusesTheTranscriptReplay(t *testing.T) {
	st := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "a", ChannelID: "c1"}, nil); err != nil {
		t.Fatal(err)
	}
	run := sessionWatchRun(clitext.NewMessages(), st, eventjournal.New(time.UnixMicro(journalTestBase)))
	for _, flag := range []string{paramHistory, paramSinceTurn} {
		_, err := run(context.Background(), contracts.Input{Args: map[string]string{paramName: "a", flag: "1"}})
		if !errors.Is(err, errSessionWatchLocalOnly) {
			t.Fatalf("session watch --%s on the daemon = %v, want the local only refusal", flag, err)
		}
	}
}

func TestSessionWatchVerb(t *testing.T) {
	st := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "a", ChannelID: "c1"}, nil); err != nil {
		t.Fatal(err)
	}
	journal := eventjournal.New(time.UnixMicro(journalTestBase))
	first := journal.Record("a", contracts.Event{T: eventwire.EventHuman, Text: "q"})
	journal.Record("a", contracts.Event{T: eventwire.EventStatus, Text: "x"})
	watch := sessionWatchRun(clitext.NewMessages(), st, journal)
	run := func(args map[string]string) ([]protocol.EventFrame, error) {
		res, err := watch(context.Background(), contracts.Input{Args: args})
		if err != nil {
			return nil, err
		}
		data, isText := renderedOK(res, true)
		if !isText {
			t.Fatalf("session watch data = %T, want JSON text", res.Data())
		}
		var events []protocol.EventFrame
		if err := json.Unmarshal([]byte(data), &events); err != nil {
			return nil, err
		}
		return events, nil
	}
	if got, err := run(map[string]string{"name": "A"}); err != nil || !framestest.Same(got, "human:q", "status:x", "caught_up:running") {
		t.Fatalf("current turn = %v, %v", framestest.Texts(got), err)
	}
	if got, err := run(map[string]string{"name": "a", "since": strconv.FormatUint(first.Seq, 10)}); err != nil || !framestest.Same(got, "status:x", "caught_up:running") {
		t.Fatalf("since the first event = %v, %v", framestest.Texts(got), err)
	}
	if _, err := run(map[string]string{"name": "a", "since": "abc"}); err == nil {
		t.Fatal("a since that is not a number must be refused")
	}
	var missing *NotFoundError
	if _, err := run(map[string]string{"name": "ghost"}); !errors.As(err, &missing) {
		t.Fatalf("unknown session err = %v, want NotFoundError", err)
	}
}
