package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher-contracts/protocol"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/host"
	"github.com/Herrscherd/herrscher/plugins/terminal/tui"

	"github.com/Herrscherd/herrscher/core/gitenv"
)

func TestSubmittingFromAnUnboundTabNoticesInFrench(t *testing.T) {
	d := startFakeDaemon(t, func([]string) (string, error) { return "", nil })
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	a, err := newAttachedDaemon(ctx, d.layout, testMessages(), host.NewMessages(), d.instance, tempStatePath(t), i18n.French)
	if err != nil {
		t.Fatal(err)
	}
	a.Submit("unbound-tab", "bonjour", nil)
	select {
	case ev := <-a.Frontend():
		const want = "herrscher : aucune session n'est plus liée à cet onglet"
		if ev.Event.Text != want || ev.Conv.ID != "unbound-tab" {
			t.Fatalf("notice = %q on %q, want %q on unbound-tab", ev.Event.Text, ev.Conv.ID, want)
		}
	default:
		t.Fatal("no notice was emitted for a tab without a session")
	}
}

func TestAttachedNoticeIsRenderedInFrench(t *testing.T) {
	events := make(chan tui.RoutedEvent, 1)
	a := newAttachedDaemonState(testMessages(), host.NewMessages(), i18n.French, nil, events)
	a.notify("tab-1", clitext.AttachNoSession, nil)
	ev := <-events
	const want = "herrscher : aucune session n'est plus liée à cet onglet"
	if ev.Event.Text != want || ev.Conv.ID != "tab-1" {
		t.Fatalf("notice = %q on %q, want %q on tab-1", ev.Event.Text, ev.Conv.ID, want)
	}
}

func TestAttachedRefusalIsRenderedInFrench(t *testing.T) {
	a := newAttachedDaemonState(testMessages(), host.NewMessages(), i18n.French, nil, nil)
	_, err := a.Dispatch([]string{"bogus"})
	const want = `commande "bogus" indisponible depuis le terminal (autorisées : session, agent)`
	if err == nil || err.Error() != want {
		t.Fatalf("refusal = %v, want %q", err, want)
	}
}

type fakeDaemon struct {
	layout         host.RuntimeLayout
	instance       string
	events         net.Conn
	acceptedEvents chan net.Conn
	argv           chan []string
	reply          func(argv []string) (string, error)
}

func startFakeDaemon(t *testing.T, reply func(argv []string) (string, error)) *fakeDaemon {
	t.Helper()
	layout := testRuntime(t)
	d := &fakeDaemon{instance: "test", layout: layout, argv: make(chan []string, 16), reply: reply}

	cmdLn, err := (&net.ListenConfig{}).Listen(context.Background(), "unix", host.CommandSocketPathIn(layout, d.instance))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { closeQuietly(cmdLn) })
	go func() {
		for {
			c, acceptErr := cmdLn.Accept()
			if acceptErr != nil {
				return
			}
			go d.handleCommand(c)
		}
	}()

	evLn, err := (&net.ListenConfig{}).Listen(context.Background(), "unix", host.EventsSocketPathIn(layout, d.instance))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { closeQuietly(evLn) })
	accepted := make(chan net.Conn, 1)
	go func() {
		c, err := evLn.Accept()
		if err != nil {
			return
		}
		accepted <- c
	}()
	t.Cleanup(func() {
		if d.events != nil {
			closeQuietly(d.events)
		}
	})
	d.acceptedEvents = accepted
	return d
}

func (d *fakeDaemon) handleCommand(c net.Conn) {
	defer closeQuietly(c)
	line, err := bufio.NewReader(c).ReadBytes('\n')
	if err != nil && len(line) == 0 {
		return
	}
	var req struct {
		Argv []string `json:"argv"`
	}
	if json.Unmarshal(line, &req) != nil {
		return
	}
	select {
	case d.argv <- req.Argv:
	default:
	}
	out, rerr := d.reply(req.Argv)
	resp := map[string]any{"protocol": protocol.Version}
	if rerr != nil {
		resp["err"] = rerr.Error()
	} else {
		resp["ok"] = out
	}
	b := mustMarshal(resp)
	if _, err := c.Write(append(b, '\n')); err != nil {
		return
	}
}

func (d *fakeDaemon) publish(t *testing.T, session string, e contracts.Event) {
	t.Helper()
	if d.events == nil {
		select {
		case d.events = <-d.acceptedEvents:
		case <-time.After(2 * time.Second):
			t.Fatal("the frontend never connected to the events socket")
		}
	}
	b := mustMarshal(protocol.EventFrame{Protocol: protocol.Version, Session: session, Event: e})
	if _, err := d.events.Write(append(b, '\n')); err != nil {
		t.Fatal(err)
	}
}

func infoJSON(sessions ...contracts.SessionInfo) string {
	b := mustMarshal(sessions)
	return string(b)
}

func TestAttachedFrontendRoutesAnEventToItsTab(t *testing.T) {
	d := startFakeDaemon(t, func(argv []string) (string, error) {
		if strings.Join(argv, " ") == "session info --json" {
			return infoJSON(contracts.SessionInfo{Name: "alpha", ChannelID: "terminal/alpha-1"}), nil
		}
		return "", nil
	})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	a, err := newAttachedDaemon(ctx, d.layout, testMessages(), host.NewMessages(), d.instance, tempStatePath(t), testLang())
	if err != nil {
		t.Fatal(err)
	}
	d.publish(t, "alpha", contracts.Event{T: eventwire.EventReply, Text: "hi", Done: true})

	select {
	case re := <-a.Frontend():
		if re.Conv.ID != "terminal/alpha-1" {
			t.Fatalf("event routed to conv %q, want the session's channel", re.Conv.ID)
		}
		if re.Event.Text != "hi" {
			t.Fatalf("event text = %q", re.Event.Text)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("no event reached the frontend")
	}
}

func TestAttachedFrontendSendsTypedLinesToTheRightSession(t *testing.T) {
	d := startFakeDaemon(t, func(argv []string) (string, error) {
		if strings.Join(argv, " ") == "session info --json" {
			return infoJSON(contracts.SessionInfo{Name: "alpha", ChannelID: "terminal/alpha-1"}), nil
		}
		return "", nil
	})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	a, err := newAttachedDaemon(ctx, d.layout, testMessages(), host.NewMessages(), d.instance, tempStatePath(t), testLang())
	if err != nil {
		t.Fatal(err)
	}
	<-d.argv

	a.Submit("terminal/alpha-1", "ship it", nil)
	select {
	case argv := <-d.argv:
		want := "session send --name alpha --origin terminal --text ship it"
		if strings.Join(argv, " ") != want {
			t.Fatalf("argv = %q, want %q", strings.Join(argv, " "), want)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("nothing reached the daemon")
	}
}

func TestAttachedFrontendRefusesVerbsTheTerminalDoesNotOwn(t *testing.T) {
	d := startFakeDaemon(t, func([]string) (string, error) { return "", nil })
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	a, err := newAttachedDaemon(ctx, d.layout, testMessages(), host.NewMessages(), d.instance, tempStatePath(t), testLang())
	if err != nil {
		t.Fatal(err)
	}
	for _, verb := range []string{"service", "plugin", "update", "set"} {
		if _, err := a.Dispatch([]string{verb, "restart"}); err == nil {
			t.Errorf("%q was accepted from an attached terminal", verb)
		}
	}
	if _, err := a.Dispatch([]string{"session", "list"}); err != nil {
		t.Errorf("session list was refused: %v", err)
	}
}

func TestAttachedFrontendReachesTheHealthAndUsageOverlays(t *testing.T) {
	d := startFakeDaemon(t, func([]string) (string, error) { return "{}", nil })
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	a, err := newAttachedDaemon(ctx, d.layout, testMessages(), host.NewMessages(), d.instance, tempStatePath(t), testLang())
	if err != nil {
		t.Fatal(err)
	}
	for _, argv := range [][]string{{"health"}, {"health", "--deep"}, {"usage", "--range", "30d"}, {"usage", "--range", "7d", "--account", "claude:pro"}} {
		if _, err := a.Dispatch(argv); err != nil {
			t.Errorf("%q was refused from an attached terminal: %v", argv, err)
		}
	}
}

func TestAttachedFrontendBindsANewSessionToTheTerminal(t *testing.T) {
	if got := strings.Join(withTerminalOnly([]string{"session", "create", "--name", "x"}), " "); got != "session create --name x --terminal_only" {
		t.Errorf("got %q", got)
	}
	if got := strings.Join(withTerminalOnly([]string{"session", "create", "--name", "x", "--gateways", "chat"}), " "); got != "session create --name x --gateways chat" {
		t.Errorf("got %q", got)
	}
	if got := strings.Join(withTerminalOnly([]string{"session", "close", "--name", "x"}), " "); got != "session close --name x" {
		t.Errorf("close must not be touched, got %q", got)
	}
}

func TestAttachingWithoutADaemonFails(t *testing.T) {
	if _, err := newAttachedDaemon(context.Background(), testRuntime(t), testMessages(), host.NewMessages(), "nobody", tempStatePath(t), testLang()); err == nil {
		t.Fatal("expected an error with no daemon listening")
	}
}

func TestScrollbackComesBackFromTheDaemon(t *testing.T) {
	d := startFakeDaemon(t, func(argv []string) (string, error) {
		switch {
		case strings.Join(argv, " ") == "session info --json":
			return infoJSON(), nil
		case argv[1] == "scrollback":
			b := mustMarshal([]contracts.ScrollbackLine{{Role: "user", Text: "hello"}})
			return string(b), nil
		}
		return "", nil
	})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	a, err := newAttachedDaemon(ctx, d.layout, testMessages(), host.NewMessages(), d.instance, tempStatePath(t), testLang())
	if err != nil {
		t.Fatal(err)
	}
	lines, err := a.Scrollback("alpha")
	if err != nil {
		t.Fatal(err)
	}
	if len(lines) != 1 || lines[0].Text != "hello" {
		t.Fatalf("scrollback = %+v", lines)
	}
}

func TestSocketPathsAreInstanceScoped(t *testing.T) {
	layout := testRuntime(t)
	if host.CommandSocketPathIn(layout, "a") == host.CommandSocketPathIn(layout, "b") {
		t.Fatal("two instances share a command socket")
	}
	if filepath.Dir(host.CommandSocketPathIn(layout, "a")) != filepath.Dir(host.EventsSocketPathIn(layout, "a")) {
		t.Fatal("the two sockets of one instance are not siblings")
	}
}

func tempStatePath(t *testing.T) string {
	t.Helper()
	return filepath.Join(t.TempDir(), "state.json")
}

func TestAttachedLaunchPlacesTheSessionInTheRepositoryOfTheServedState(t *testing.T) {
	workspace := t.TempDir()
	repo := filepath.Join(workspace, "herrscher")
	if err := os.MkdirAll(repo, 0o755); err != nil {
		t.Fatal(err)
	}
	if out, err := gitenv.Command(context.Background(), "init", "-q", repo).CombinedOutput(); err != nil {
		t.Fatalf("git init: %v: %s", err, out)
	}
	statePath := tempStatePath(t)
	if err := os.WriteFile(statePath, []byte(`{"format":1,"workspace":`+strconv.Quote(workspace)+`}`), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("STATE_DIR", t.TempDir())
	t.Chdir(repo)

	argv := attachedLaunch(context.Background(), statePath, "work")
	if !containsPair(argv, "--project", "herrscher") {
		t.Fatalf("attachedLaunch = %v, want --project herrscher from the attached state", argv)
	}
}

func containsPair(argv []string, flag, value string) bool {
	for idx := 0; idx+1 < len(argv); idx++ {
		if argv[idx] == flag && argv[idx+1] == value {
			return true
		}
	}
	return false
}

func TestUnansweredSessionListIsNotRequestedTwiceInAGivenSecond(t *testing.T) {
	asked := 0
	attached := newAttachedDaemonState(testMessages(), host.NewMessages(), i18n.English, nil, nil)
	attached.send = func([]string) (string, error) {
		asked++
		return "", errors.New("daemon down")
	}

	attached.Sessions()
	attached.Sessions()

	if asked != 1 {
		t.Fatalf("the daemon was asked %d times within one cache window, want 1", asked)
	}
}

func TestAttachedPumpShowsTheProtocolRefusalAndStops(t *testing.T) {
	events := make(chan tui.RoutedEvent, 2)
	daemon := newAttachedDaemonState(testMessages(), host.NewMessages(), i18n.English, nil, events)
	daemon.channelOf[""] = "channel"
	stream := make(chan host.DaemonEvent, 2)
	stream <- host.DaemonEvent{Err: errors.New("events socket refused")}
	stream <- host.DaemonEvent{Event: contracts.Event{T: eventwire.EventChunk, Text: "late"}}
	close(stream)
	daemon.pump(stream)
	got := <-events
	if got.Event.T != eventwire.EventNotice || got.Event.Notice == nil || got.Event.Notice.Code != contracts.CodeUnexpected {
		t.Fatalf("refusal shown as %+v", got.Event)
	}
	if _, more := <-events; more {
		t.Fatal("events after the refusal were shown")
	}
}
