package tui

import (
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/eventwire"
)

func newTestModel() *model { return newModel(testMessages(), nil) }

func quietLog() *slog.Logger { return slog.New(slog.DiscardHandler) }

func runCmd(cmd tea.Cmd) tea.Msg {
	if cmd == nil {
		return nil
	}
	return cmd()
}

func TestRoutedEventLandsInOwnTab(t *testing.T) {
	m := newTestModel()
	m.route(RoutedEvent{Conv: contracts.Conversation{ID: "a"}, Event: contracts.Event{T: eventwire.EventChunk, Text: "hello-a"}})
	m.route(RoutedEvent{Conv: contracts.Conversation{ID: "b"}, Event: contracts.Event{T: eventwire.EventChunk, Text: "hello-b"}})

	if got := tabText(m.tabs["a"]); !strings.Contains(got, "hello-a") {
		t.Fatalf("tab a missing its line: %q", got)
	}
	if got := tabText(m.tabs["b"]); strings.Contains(got, "hello-a") {
		t.Fatalf("tab b leaked tab a's line: %q", got)
	}
}

func TestUnreadSetOnInactiveTab(t *testing.T) {
	m := newTestModel()
	m.ensureTab("a")
	m.route(RoutedEvent{Conv: contracts.Conversation{ID: "b"}, Event: contracts.Event{T: eventwire.EventChunk, Text: "x"}})
	if !m.tabs["b"].unread {
		t.Fatal("event on inactive tab b must mark it unread")
	}
	if m.tabs["a"].unread {
		t.Fatal("active tab a must not be unread")
	}
}

func TestSwitchTabClearsUnread(t *testing.T) {
	m := newTestModel()
	m.ensureTab("a")
	m.ensureTab("b")
	m.tabs["b"].unread = true
	m.active = "a"
	m.switchTab(1)
	if m.active != "b" {
		t.Fatalf("active = %q, want b", m.active)
	}
	if m.tabs["b"].unread {
		t.Fatal("switching to b must clear its unread")
	}
}

func TestRenderEventShowsCostPerTab(t *testing.T) {
	m := newTestModel()
	m.route(RoutedEvent{Conv: contracts.Conversation{ID: "a"}, Event: contracts.Event{T: eventwire.EventReply, Text: "done", Done: true, Cost: 0.0042}})
	joined := tabText(m.tabs["a"])
	if !strings.Contains(joined, "done") || !strings.Contains(joined, "$0.0042") {
		t.Fatalf("cost/reply dropped: %q", joined)
	}
}

func TestRenderEventOmitsZeroCost(t *testing.T) {
	m := startedModel(&fakeBackend{})
	m.route(RoutedEvent{Conv: contracts.Conversation{ID: "a"}, Event: contracts.Event{T: eventwire.EventReply, Text: "done", Done: true}})
	for _, e := range m.tabs["a"].entries {
		if strings.Contains(e.text, "$") {
			t.Fatalf("zero-cost turn must not show a cost line; got %q", e.text)
		}
	}
}

func TestRenderEventMarksAbandonedPerTab(t *testing.T) {
	m := newTestModel()
	m.route(RoutedEvent{Conv: contracts.Conversation{ID: "a"}, Event: contracts.Event{T: eventwire.EventAbandoned}})
	if !strings.Contains(tabText(m.tabs["a"]), "turn abandoned") {
		t.Fatal("abandoned not surfaced")
	}
}

type closedSession struct {
	name  string
	force bool
}

type fakeBackend struct {
	refuseInterrupt bool
	dispatched      [][]string
	replies         map[string]string
	seen            []string
	closed          []closedSession
	sessions        []contracts.SessionInfo
	fe              chan RoutedEvent
	scrollback      map[string][]contracts.ScrollbackLine
	scrollbackErr   error
	resumed         []string
	submitted       []submittedTurn
	interrupted     []string
	picks           []pickedChoice
	overview        string
	overviewErr     error
	startName       string
	startChannel    string
	startErr        error
}

type pickedChoice struct {
	channel string
	value   string
}

func (f *fakeBackend) Overview() (string, error) { return f.overview, f.overviewErr }

func (f *fakeBackend) StartSession() (string, error) {
	if f.startErr != nil {
		return "", f.startErr
	}
	f.sessions = append(f.sessions, contracts.SessionInfo{Name: f.startName, ChannelID: f.startChannel})
	return f.startName, nil
}

type submittedTurn struct {
	channel string
	text    string
	atts    []Attachment
}

func (f *fakeBackend) Frontend() <-chan RoutedEvent { return f.fe }
func (f *fakeBackend) Submit(channel, text string, atts []Attachment) {
	f.submitted = append(f.submitted, submittedTurn{channel: channel, text: text, atts: atts})
}
func (f *fakeBackend) Sessions() []contracts.SessionInfo { return f.sessions }
func (f *fakeBackend) Dispatch(args []string) (string, error) {
	f.dispatched = append(f.dispatched, args)
	if reply, ok := f.replies[strings.Join(args, " ")]; ok {
		return reply, nil
	}
	return "ok", nil
}

func (f *fakeBackend) Seen(name string) { f.seen = append(f.seen, name) }

func (f *fakeBackend) Close(name string, force bool) (string, error) {
	f.closed = append(f.closed, closedSession{name: name, force: force})
	return "ok", nil
}

func (f *fakeBackend) Scrollback(name string) ([]contracts.ScrollbackLine, error) {
	return f.scrollback[name], f.scrollbackErr
}

func (f *fakeBackend) Resume(name string) (string, error) {
	f.resumed = append(f.resumed, name)
	return "resumed " + name, nil
}

func (f *fakeBackend) Pick(channel, value string) bool {
	f.picks = append(f.picks, pickedChoice{channel: channel, value: value})
	return true
}

func (f *fakeBackend) Interrupt(name string) bool {
	f.interrupted = append(f.interrupted, name)
	return !f.refuseInterrupt
}

func (f *fakeBackend) Commands() []CommandSpec {
	return []CommandSpec{
		{Name: "session create", Args: "--name <name>", Desc: "start a session"},
		{Name: "session list", Desc: "list sessions"},
		{Name: "agent create", Args: "--name <name>", Desc: "add an agent"},
	}
}

func TestSlashLineDispatches(t *testing.T) {
	f := &fakeBackend{}
	m := startedModel(f)
	m.ensureTab("a")
	m.input.SetValue("/session list")
	runCmd(m.handleEnter())
	if len(f.dispatched) != 1 || f.dispatched[0][0] != "session" {
		t.Fatalf("slash line not dispatched: %+v", f.dispatched)
	}
}

func TestBareSlashDoesNotDispatch(t *testing.T) {
	f := &fakeBackend{}
	m := startedModel(f)
	m.ensureTab("a")
	m.active = "a"
	m.input.SetValue("/")
	runCmd(m.handleEnter())
	if len(f.dispatched) != 0 {
		t.Fatalf("bare / must not dispatch a command: %+v", f.dispatched)
	}
}

func TestPlainLineSubmits(t *testing.T) {
	f := &fakeBackend{}
	m := startedModel(f)
	m.ensureTab("a")
	m.input.SetValue("hello world")
	runCmd(m.handleEnter())
	if len(f.dispatched) != 0 {
		t.Fatalf("plain line must not dispatch: %+v", f.dispatched)
	}
}

func TestFirstLineWithoutSessionStartsOneAndSubmitsIt(t *testing.T) {
	f := &fakeBackend{startName: "herrscher", startChannel: "c1"}
	m := startedModel(f)
	m.input.SetValue("hello")
	started, ok := runCmd(m.handleEnter()).(sessionStartedMsg)
	if !ok {
		t.Fatal("enter with no session must start one")
	}
	m.handleSessionStarted(started)
	if m.active != "c1" {
		t.Fatalf("active tab = %q, want the started session c1", m.active)
	}
	if queued := m.tabs["c1"].queued; len(queued) != 1 || queued[0].text != "hello" {
		t.Fatalf("queued = %+v, want hello on c1", queued)
	}
}

func TestFailedSessionStartGivesTheLineBack(t *testing.T) {
	f := &fakeBackend{startErr: errors.New("daemon down")}
	m := startedModel(f)
	m.input.SetValue("hello")
	started, ok := runCmd(m.handleEnter()).(sessionStartedMsg)
	if !ok {
		t.Fatal("enter with no session must start one")
	}
	runCmd(m.handleSessionStarted(started))
	if got := m.input.Value(); got != "hello" {
		t.Fatalf("composer = %q, want the line given back", got)
	}
	if !strings.Contains(m.flash, "daemon down") {
		t.Fatalf("flash = %q, want the failure reason", m.flash)
	}
	if len(f.submitted) != 0 {
		t.Fatalf("nothing may be submitted after a failed start: %+v", f.submitted)
	}
}

func TestFailedSessionStartKeepsWhatWasTypedWhileOpening(t *testing.T) {
	f := &fakeBackend{startErr: errors.New("daemon down")}
	m := startedModel(f)
	m.input.SetValue("hello")
	started, ok := runCmd(m.handleEnter()).(sessionStartedMsg)
	if !ok {
		t.Fatal("enter with no session must start one")
	}
	m.input.SetValue(m.input.Value() + "\nsecond line typed while opening")
	runCmd(m.handleSessionStarted(started))
	if got, want := m.input.Value(), "hello\nsecond line typed while opening"; got != want {
		t.Fatalf("composer after failed start = %q, want %q: the original line and the one typed meanwhile must both survive", got, want)
	}
}

func TestReopenedTabSeedsDimmedScrollback(t *testing.T) {
	f := &fakeBackend{
		sessions: []contracts.SessionInfo{{Name: "s", ChannelID: "c"}},
		scrollback: map[string][]contracts.ScrollbackLine{
			"s": {{Role: "user", Text: "old-q"}, {Role: "assistant", Text: "old-a"}},
		},
	}
	m := startedModel(f)
	syncLoaded(m)
	m.route(RoutedEvent{Conv: contracts.Conversation{ID: "c"}, Event: contracts.Event{T: eventwire.EventChunk, Text: "live"}})
	joined := tabText(m.tabs["c"])
	if !strings.Contains(joined, "old-q") || !strings.Contains(joined, "old-a") {
		t.Fatalf("scrollback not seeded: %q", joined)
	}
	if qi, li := strings.Index(joined, "old-q"), strings.Index(joined, "live"); qi < 0 || li < 0 || qi > li {
		t.Fatalf("scrollback must precede live output: %q", joined)
	}
}

func TestSyncTabsSkipsArchived(t *testing.T) {
	f := &fakeBackend{sessions: []contracts.SessionInfo{
		{Name: "live", ChannelID: "c1"},
		{Name: "arch", ChannelID: "c2", Archived: true},
	}}
	m := startedModel(f)
	syncLoaded(m)
	if _, ok := m.tabs["c1"]; !ok {
		t.Fatal("live session must get a tab")
	}
	if _, ok := m.tabs["c2"]; ok {
		t.Fatal("archived session must not auto-open a tab")
	}
}

func TestSlashResumeOpensPicker(t *testing.T) {
	f := &fakeBackend{sessions: []contracts.SessionInfo{{Name: "a", ChannelID: "c", Archived: true, Resumable: true}}}
	m := startedModel(f)
	m.input.SetValue("/resume")
	runCmd(m.handleEnter())
	if !m.resumeOpen {
		t.Fatal("/resume must open the picker")
	}
	if len(f.dispatched) != 0 {
		t.Fatalf("/resume must not dispatch to backend: %+v", f.dispatched)
	}
}

func TestResumePickerRevivesArchivedAndFocusesLive(t *testing.T) {
	f := &fakeBackend{
		sessions: []contracts.SessionInfo{
			{Name: "live", ChannelID: "cl", LastTs: "2026-07-20T10:00:00Z"},
			{Name: "arch", ChannelID: "ca", Archived: true, Resumable: true, LastTs: "2026-07-20T12:00:00Z"},
		},
		scrollback: map[string][]contracts.ScrollbackLine{
			"arch": {{Role: "user", Text: "past"}},
		},
	}
	m := startedModel(f)
	syncLoaded(m)

	m.openResume()
	if !m.resumeOpen {
		t.Fatal("picker should be open")
	}
	if len(m.resumeRows) != 2 || m.resumeRows[0].Name != "arch" {
		t.Fatalf("rows not sorted by LastTs desc: %+v", m.resumeRows)
	}

	cmd := m.chooseResume()
	loadHistory(m)
	if m.active != "ca" {
		t.Fatalf("archived choice must focus its tab; active=%q", m.active)
	}
	if _, ok := m.tabs["ca"]; !ok {
		t.Fatal("archived choice must open a tab")
	}
	if got := tabText(m.tabs["ca"]); !strings.Contains(got, "past") {
		t.Fatalf("reopened tab not seeded with scrollback: %q", got)
	}
	runCmd(cmd)
	if len(f.resumed) != 1 || f.resumed[0] != "arch" {
		t.Fatalf("archived choice must call Resume: %+v", f.resumed)
	}

	m.openResume()
	for i, r := range m.resumeRows {
		if r.Name == "live" {
			m.resumeIdx = i
		}
	}
	cmd = m.chooseResume()
	if m.active != "cl" {
		t.Fatalf("live choice must focus its tab; active=%q", m.active)
	}
	runCmd(cmd)
	if len(f.resumed) != 1 {
		t.Fatalf("live choice must not call Resume: %+v", f.resumed)
	}
}

func TestClosedEventRemovesTab(t *testing.T) {
	m := startedModel(&fakeBackend{})
	m.ensureTab("a")
	m.ensureTab("b")
	m.route(RoutedEvent{Conv: contracts.Conversation{ID: "b"}, Event: contracts.Event{T: eventwire.EventClosed}})
	if _, ok := m.tabs["b"]; ok {
		t.Fatal("closed event must remove tab b")
	}
	for _, ch := range m.order {
		if ch == "b" {
			t.Fatal("closed tab still in order")
		}
	}
}

func TestSyncTabsFromSessions(t *testing.T) {
	f := &fakeBackend{sessions: []contracts.SessionInfo{{Name: "alpha", ChannelID: "terminal/alpha-1"}}}
	m := startedModel(f)
	syncLoaded(m)
	tb, ok := m.tabs["terminal/alpha-1"]
	if !ok || tb.label != "alpha" {
		t.Fatalf("tab not synced/labelled from Sessions(): %+v", m.tabs)
	}
}

func TestTabBusyLifecycle(t *testing.T) {
	m := startedModel(&fakeBackend{})
	m.route(RoutedEvent{Conv: contracts.Conversation{ID: "a"}, Event: contracts.Event{T: eventwire.EventStatus, Text: "working"}})
	if !m.tabs["a"].busy {
		t.Fatal("status must mark tab busy")
	}
	m.route(RoutedEvent{Conv: contracts.Conversation{ID: "a"}, Event: contracts.Event{T: eventwire.EventReply, Text: "done", Done: true, Cost: 0.01}})
	if m.tabs["a"].busy {
		t.Fatal("done reply must clear busy")
	}
	if m.tabs["a"].lastCost != 0.01 {
		t.Fatalf("lastCost = %v", m.tabs["a"].lastCost)
	}
}

func TestResizeSyncsViewport(t *testing.T) {
	m := startedModel(&fakeBackend{})
	m.ensureTab("a")
	m.tabs["a"].entries = []entry{{role: roleAgent, text: "line1"}, {role: roleAgent, text: "line2"}, {role: roleAgent, text: "line3"}}
	m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	wantHeight := 30 - m.chromeHeight()
	if m.vp.Width != 100 || m.vp.Height != wantHeight {
		t.Fatalf("resize: vp.Width=%d (want 100), vp.Height=%d (want %d)", m.vp.Width, m.vp.Height, wantHeight)
	}
}

func TestHelpReducesViewportHeight(t *testing.T) {
	m := startedModel(&fakeBackend{})
	m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	base := m.vp.Height
	m.toggleHelp()
	if m.vp.Height != base-1 {
		t.Fatalf("shortcuts panel must shrink viewport by its one line: base=%d now=%d", base, m.vp.Height)
	}
	m.toggleHelp()
	if m.vp.Height != base {
		t.Fatalf("hiding help must restore viewport height: base=%d now=%d", base, m.vp.Height)
	}
}

func TestHelpToggle(t *testing.T) {
	m := startedModel(&fakeBackend{})
	if m.showHelp {
		t.Fatal("help off by default")
	}
	m.toggleHelp()
	if !m.showHelp {
		t.Fatal("help must toggle on")
	}
}

func TestCloseActiveDispatchesClose(t *testing.T) {
	f := &fakeBackend{}
	m := startedModel(f)
	tb := m.ensureTab("terminal/alpha-1")
	tb.label = "alpha"
	m.active = "terminal/alpha-1"
	runCmd(m.confirmClose())
	if len(f.closed) != 1 {
		t.Fatalf("close not issued: %+v", f.closed)
	}
	if f.closed[0].name != "alpha" || f.closed[0].force {
		t.Fatalf("close mismatch: got %+v, want {alpha false}", f.closed[0])
	}
	if len(f.dispatched) != 0 {
		t.Fatalf("close must use the typed seam, not argv dispatch: %+v", f.dispatched)
	}
}

func TestSlashSessionCloseClosesTheActiveSession(t *testing.T) {
	for _, line := range []string{"/session close", "/session close --name", "/session close --force"} {
		f := &fakeBackend{}
		m := startedModel(f)
		tb := m.ensureTab("terminal/alpha-1")
		tb.label = "alpha"
		m.active = "terminal/alpha-1"
		m.input.SetValue(line)
		runCmd(m.handleEnter())
		if len(f.closed) != 1 {
			t.Fatalf("%q: close not issued: %+v", line, f.closed)
		}
		if f.closed[0].name != "alpha" {
			t.Fatalf("%q: closed %q, want the active session", line, f.closed[0].name)
		}
		if want := strings.Contains(line, "--force"); f.closed[0].force != want {
			t.Fatalf("%q: force = %v, want %v", line, f.closed[0].force, want)
		}
		if len(f.dispatched) != 0 {
			t.Fatalf("%q: close must use the typed seam, not argv dispatch: %+v", line, f.dispatched)
		}
	}
}

func TestSlashSessionCloseHonoursAnExplicitName(t *testing.T) {
	for _, line := range []string{"/session close --name beta", "/session close --name=beta", "/session close beta"} {
		f := &fakeBackend{}
		m := startedModel(f)
		tb := m.ensureTab("terminal/alpha-1")
		tb.label = "alpha"
		m.active = "terminal/alpha-1"
		m.input.SetValue(line)
		runCmd(m.handleEnter())
		if len(f.closed) != 1 || f.closed[0].name != "beta" {
			t.Fatalf("%q: closed %+v, want beta", line, f.closed)
		}
	}
}

func TestAbandonedSetsDisconnected(t *testing.T) {
	m := startedModel(&fakeBackend{})
	m.route(RoutedEvent{Conv: contracts.Conversation{ID: "a"}, Event: contracts.Event{T: eventwire.EventAbandoned}})
	if !m.tabs["a"].disconnected {
		t.Fatal("abandoned must set disconnected")
	}
	m.route(RoutedEvent{Conv: contracts.Conversation{ID: "a"}, Event: contracts.Event{T: eventwire.EventChunk, Text: "hi"}})
	if m.tabs["a"].disconnected {
		t.Fatal("chunk must clear disconnected")
	}
}

func TestQuestionMarkTogglesHelpWhenEmpty(t *testing.T) {
	m := startedModel(&fakeBackend{})
	if m.showHelp {
		t.Fatal("help must start off")
	}
	msg := tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("?")}
	m.Update(msg)
	if !m.showHelp {
		t.Fatal("? with empty input must toggle help on")
	}
	m.Update(msg)
	if m.showHelp {
		t.Fatal("? with empty input must toggle help off")
	}
}

func TestQuestionMarkTypedWhenInputNonEmpty(t *testing.T) {
	m := startedModel(&fakeBackend{})
	m.input.SetValue("foo")
	if m.showHelp {
		t.Fatal("help must start off")
	}
	msg := tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("?")}
	m.Update(msg)
	if m.showHelp {
		t.Fatal("? with non-empty input must not toggle help")
	}
	if !strings.Contains(m.input.Value(), "?") {
		t.Fatalf("? must be typed into input: got %q", m.input.Value())
	}
}

func TestShortcutsPanelListsTheMainKeys(t *testing.T) {
	m := newTestModel()
	panel := m.helpView()
	for _, want := range []string{"esc interrupt", "\\⏎ newline", "/ commands", "@ files"} {
		if !strings.Contains(panel, want) {
			t.Fatalf("shortcuts panel missing %q: %q", want, panel)
		}
	}
}

func TestHistoryRecallsLastPrompt(t *testing.T) {
	f := &fakeBackend{}
	m := startedModel(f)
	m.ensureTab("a")
	m.active = "a"
	m.ready = true
	m.input.SetValue("first message")
	runCmd(m.handleEnter())
	if m.input.Value() != "" {
		t.Fatalf("composer must clear after submit, got %q", m.input.Value())
	}
	m.Update(tea.KeyMsg{Type: tea.KeyUp})
	if m.input.Value() != "first message" {
		t.Fatalf("↑ must recall last prompt, got %q", m.input.Value())
	}
}

func TestSpinnerHintShowsTokensAndCost(t *testing.T) {
	m := newTestModel()
	tb := &tab{
		channel:   "a",
		busy:      true,
		tokens:    3400,
		lastCost:  0.02,
		startedAt: time.Now().Add(-5 * time.Second),
	}
	hint := m.spinnerHint(tb)
	for _, want := range []string{"esc to interrupt", "5s", "↑ 3.4k", "$0.02"} {
		if !strings.Contains(hint, want) {
			t.Fatalf("spinner hint missing %q: %q", want, hint)
		}
	}
}

func TestFormatTokens(t *testing.T) {
	cases := map[int]string{0: "0", 42: "42", 999: "999", 3400: "3.4k", 12000: "12.0k"}
	for in, want := range cases {
		if got := formatTokens(in); got != want {
			t.Fatalf("formatTokens(%d) = %q, want %q", in, got, want)
		}
	}
}

func TestSessionSwitchOpensAndFocuses(t *testing.T) {
	f := &fakeBackend{sessions: []contracts.SessionInfo{
		{Name: "one", ChannelID: "one"},
		{Name: "two", ChannelID: "two"},
	}}
	m := startedModel(f)
	m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	m.ensureTab("one")
	m.active = "one"
	m.input.SetValue("/session switch")
	runCmd(m.handleEnter())
	if !m.switchOpen {
		t.Fatal("/session switch must open the switcher")
	}
	m.switchIdx = 1
	m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if m.switchOpen {
		t.Fatal("switcher must close after a selection")
	}
	if m.active != "two" {
		t.Fatalf("switch must focus the chosen session, active = %q", m.active)
	}
}

func TestEscInterruptsActiveTurn(t *testing.T) {
	f := &fakeBackend{sessions: []contracts.SessionInfo{{Name: "a", ChannelID: "a"}}}
	m := startedModel(f)
	m.ensureTab("a")
	m.active = "a"
	m.ready = true
	m.tabs["a"].busy = true
	m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if len(f.interrupted) != 1 || f.interrupted[0] != "a" {
		t.Fatalf("esc during a turn must interrupt the active session: %+v", f.interrupted)
	}
}

func TestPendingCloseCtrlCQuits(t *testing.T) {
	m := startedModel(&fakeBackend{})
	m.pendingClose = true
	if !m.pendingClose {
		t.Fatal("pendingClose must be true")
	}
	msg := tea.KeyMsg{Type: tea.KeyCtrlC}
	_, cmd := m.Update(msg)
	if m.pendingClose {
		t.Fatal("Ctrl+C during pendingClose must clear pendingClose")
	}
	if cmd == nil {
		t.Fatal("Ctrl+C during pendingClose must return a quit command")
	}
}

func TestPendingCloseEscQuits(t *testing.T) {
	m := startedModel(&fakeBackend{})
	m.pendingClose = true
	msg := tea.KeyMsg{Type: tea.KeyEsc}
	_, cmd := m.Update(msg)
	if m.pendingClose {
		t.Fatal("Esc during pendingClose must clear pendingClose")
	}
	if cmd == nil {
		t.Fatal("Esc during pendingClose must return a quit command")
	}
}

func TestPendingCloseOtherKeyCancels(t *testing.T) {
	m := startedModel(&fakeBackend{})
	m.pendingClose = true
	msg := tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("n")}
	_, cmd := m.Update(msg)
	if m.pendingClose {
		t.Fatal("non-y key during pendingClose must clear pendingClose")
	}
	if cmd != nil {
		t.Fatalf("non-y key during pendingClose must return nil cmd, got %v", cmd)
	}
}

func tabText(tb *tab) string {
	parts := make([]string, len(tb.entries))
	for index := range tb.entries {
		parts[index] = tb.entries[index].text
	}
	return strings.Join(parts, "\n")
}

func tabLineCount(tb *tab, needle string) int {
	n := 0
	for index := range tb.entries {
		if strings.Contains(tb.entries[index].text, needle) {
			n++
		}
	}
	return n
}

func TestSubmitMarksBusyImmediately(t *testing.T) {
	m := startedModel(&fakeBackend{})
	m.ensureTab("a")
	m.active = "a"
	m.input.SetValue("hello")
	runCmd(m.handleEnter())
	tb := m.tabs["a"]
	if !tb.busy {
		t.Fatal("submit must mark the tab busy immediately, before any backend event")
	}
	if tb.streamed {
		t.Fatal("submit must reset streamed so the thinking line shows until the first chunk")
	}
	if tabLineCount(tb, "hello") != 1 {
		t.Fatalf("the submitted line must be echoed exactly once: %+v", tb.entries)
	}
}

func TestStreamedReplyNotDuplicated(t *testing.T) {
	m := startedModel(&fakeBackend{})
	m.ensureTab("a")
	m.route(RoutedEvent{Conv: contracts.Conversation{ID: "a"}, Event: contracts.Event{T: eventwire.EventChunk, Text: "the answer"}})
	m.route(RoutedEvent{Conv: contracts.Conversation{ID: "a"}, Event: contracts.Event{T: eventwire.EventReply, Text: "the answer", Done: true}})
	if got := tabLineCount(m.tabs["a"], "the answer"); got != 1 {
		t.Fatalf("streamed reply must render once, not per-event: got %d\n%+v", got, m.tabs["a"].entries)
	}
	if m.tabs["a"].busy {
		t.Fatal("done reply must clear busy")
	}
}

func TestNonStreamedReplyRendersOnce(t *testing.T) {
	m := startedModel(&fakeBackend{})
	m.ensureTab("a")
	m.route(RoutedEvent{Conv: contracts.Conversation{ID: "a"}, Event: contracts.Event{T: eventwire.EventReply, Text: "direct answer", Done: true}})
	if got := tabLineCount(m.tabs["a"], "direct answer"); got != 1 {
		t.Fatalf("non-streamed reply must render exactly once: got %d\n%+v", got, m.tabs["a"].entries)
	}
}

func TestThinkingLineDerivedWhileBusyNoStream(t *testing.T) {
	m := sizedTestModel(t, 80)
	tb := m.ensureTab("a")
	tb.busy = true
	tb.streamed = false
	if tabLineCount(tb, roleThinking) != 0 {
		t.Fatal("thinking indicator must not be appended to tab.lines")
	}
	if !strings.Contains(m.thinkingContent(), testTranslator().t("tui.common.working", nil)) {
		t.Fatal("thinkingContent must show the busy line while the turn runs")
	}
	tb.busy = false
	if strings.Contains(m.thinkingContent(), testTranslator().t("tui.common.working", nil)) {
		t.Fatal("the busy line must disappear once the turn is over")
	}
}

func TestAnyBusyReflectsTabs(t *testing.T) {
	m := startedModel(&fakeBackend{})
	m.ensureTab("a")
	m.ensureTab("b")
	if m.anyBusy() {
		t.Fatal("no tab busy → anyBusy false")
	}
	m.tabs["b"].busy = true
	if !m.anyBusy() {
		t.Fatal("one busy tab → anyBusy true")
	}
}

func TestPaletteOpensAndCompletes(t *testing.T) {
	m := startedModel(&fakeBackend{})
	m.ensureTab("a")
	m.active = "a"
	if m.paletteOpen() {
		t.Fatal("palette must be closed with empty input")
	}
	m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("/")})
	if !m.paletteOpen() {
		t.Fatal("typing / must open the palette")
	}
	m.input.SetValue("/session create")
	m.Update(tea.KeyMsg{Type: tea.KeyTab})
	if m.input.Value() != "/session create --name " {
		t.Fatalf("Tab must complete and pre-seed the flag: got %q", m.input.Value())
	}
}

func TestSpinnerStartsOnBusyStopsWhenIdle(t *testing.T) {
	m := startedModel(&fakeBackend{})
	m.ensureTab("a")
	m.active = "a"
	if m.spinning {
		t.Fatal("spinner must be idle at rest: no timer scheduled when nothing animates")
	}
	m.input.SetValue("hi")
	_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if !m.spinning || cmd == nil {
		t.Fatal("submit must flip busy and start the spinner")
	}
	if m.ensureSpin() != nil {
		t.Fatal("ensureSpin must not schedule a second ticker while one runs")
	}
	m.tabs["a"].busy = false
	_, cmd = m.Update(spinMsg{})
	if m.spinning || cmd != nil {
		t.Fatal("spinMsg while idle must stop the timer, scheduling no further frames")
	}
}

func TestPaletteEscClosesWithoutQuitting(t *testing.T) {
	m := startedModel(&fakeBackend{})
	m.input.SetValue("/session")
	_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if cmd != nil {
		t.Fatal("Esc while the palette is open must close it, not quit")
	}
	if m.paletteOpen() {
		t.Fatalf("Esc must clear the query: got %q", m.input.Value())
	}
}

func TestThinkingEventReachesTheTranscript(t *testing.T) {
	m := newTestModel()
	tb := m.ensureTab("a")
	m.renderInto(tb, contracts.Event{T: eventwire.EventThinking, Text: "weighing two options"})
	if len(tb.entries) != 1 || tb.entries[0].role != roleThinking {
		t.Fatalf("a thinking event must append a thinking entry: %+v", tb.entries)
	}
	if tb.entries[0].text != "weighing two options" {
		t.Fatalf("thinking text = %q", tb.entries[0].text)
	}
}

func TestHostErrorRendersAsAnError(t *testing.T) {
	m := newTestModel()
	tb := m.ensureTab("a")
	m.renderInto(tb, contracts.Event{T: eventwire.EventStatus, Text: hostErrPrefix + "the worktree is dirty"})
	m.renderInto(tb, contracts.Event{T: eventwire.EventStatus, Text: "Read core/parse.go"})
	if tb.entries[0].role != roleError {
		t.Fatalf("a flagged line must be an error, got %q", tb.entries[0].role)
	}
	if tb.entries[1].role != roleTool {
		t.Fatalf("a tool line must stay a tool, got %q", tb.entries[1].role)
	}
}

func TestNoticeStatusRendersInTheLanguageOfTheTranscript(t *testing.T) {
	notice := contracts.Notice{Code: contracts.CodeTurnTokenCeiling, Args: []contracts.Arg{contracts.Text("Spent", "80"), contracts.Text("Margin", "20")}}
	cases := []struct {
		lang i18n.Language
		want string
	}{
		{i18n.English, "turn interrupted, token ceiling reached (80 tokens this turn, margin 20)"},
		{i18n.French, "tour interrompu, plafond de tokens atteint (80 tokens sur ce tour, marge 20)"},
	}
	for _, tc := range cases {
		m := newTestModel()
		m.localize(tc.lang)
		tb := m.ensureTab("a")
		m.renderInto(tb, contracts.Event{T: eventwire.EventStatus, Notice: &notice})
		if got := tb.entries[0].text; got != tc.want {
			t.Fatalf("status notice in %v = %q, want %q", tc.lang, got, tc.want)
		}
	}
}

func TestHostFailureOnReplyRendersAsAnError(t *testing.T) {
	m := newTestModel()
	m.route(RoutedEvent{
		Conv:  contracts.Conversation{ID: "a"},
		Event: contracts.Event{T: eventwire.EventReply, Done: true, Text: hostErrPrefix + "backend exited 1"},
	})
	entries := m.tabs["a"].entries
	if len(entries) != 1 || entries[0].role != roleError {
		t.Fatalf("a marked reply must render as an error: %+v", entries)
	}
	if entries[0].text != "backend exited 1" {
		t.Fatalf("the marker must be stripped, the glyph carries it: %q", entries[0].text)
	}
}

func TestEmptyThinkingIsDropped(t *testing.T) {
	m := newTestModel()
	m.route(RoutedEvent{Conv: contracts.Conversation{ID: "a"}, Event: contracts.Event{T: eventwire.EventThinking, Text: "  "}})
	if n := len(m.tabs["a"].entries); n != 0 {
		t.Fatalf("an empty thinking event must add no entry, got %d", n)
	}
	if !m.tabs["a"].busy {
		t.Fatal("it must still mark the turn busy")
	}
}

func TestCtrlCInterruptsTheTurnThenQuits(t *testing.T) {
	f := &fakeBackend{sessions: []contracts.SessionInfo{{Name: "a", ChannelID: "a"}}}
	m := startedModel(f)
	m.ensureTab("a")
	m.active = "a"
	m.ready = true
	m.tabs["a"].busy = true

	_, first := m.Update(tea.KeyMsg{Type: tea.KeyCtrlC})
	if len(f.interrupted) != 1 || f.interrupted[0] != "a" {
		t.Fatalf("the first Ctrl+C during a turn must interrupt it: %+v", f.interrupted)
	}
	if first != nil {
		t.Fatal("the first Ctrl+C during a turn must not quit")
	}

	_, second := m.Update(tea.KeyMsg{Type: tea.KeyCtrlC})
	if len(f.interrupted) != 1 {
		t.Fatalf("the second Ctrl+C must not interrupt again: %+v", f.interrupted)
	}
	if second == nil {
		t.Fatal("the second Ctrl+C must quit")
	}
	if _, ok := second().(tea.QuitMsg); !ok {
		t.Fatal("the second Ctrl+C must return the quit command")
	}
}

func TestCtrlCQuitsWhenNoTurnIsRunning(t *testing.T) {
	f := &fakeBackend{sessions: []contracts.SessionInfo{{Name: "a", ChannelID: "a"}}}
	m := startedModel(f)
	m.ensureTab("a")
	m.active = "a"
	m.ready = true

	_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyCtrlC})
	if cmd == nil {
		t.Fatal("Ctrl+C with no running turn must quit")
	}
	if len(f.interrupted) != 0 {
		t.Fatalf("no turn is running, nothing to interrupt: %+v", f.interrupted)
	}
}

func TestCtrlCNoticesWhenNothingWasInterrupted(t *testing.T) {
	f := &fakeBackend{sessions: []contracts.SessionInfo{{Name: "a", ChannelID: "a"}}, refuseInterrupt: true}
	m := startedModel(f)
	m.ensureTab("a")
	m.active = "a"
	m.ready = true
	m.tabs["a"].busy = true

	m.Update(tea.KeyMsg{Type: tea.KeyCtrlC})
	if m.flash == "" {
		t.Fatal("a Ctrl+C that interrupted nothing must say so")
	}
	_, second := m.Update(tea.KeyMsg{Type: tea.KeyCtrlC})
	if second == nil {
		t.Fatal("the next Ctrl+C must quit, so the user is never trapped")
	}
}

func TestCtrlCDuringAPendingCloseInterruptsTheTurn(t *testing.T) {
	f := &fakeBackend{sessions: []contracts.SessionInfo{{Name: "a", ChannelID: "a"}}}
	m := startedModel(f)
	m.ensureTab("a")
	m.active = "a"
	m.ready = true
	m.tabs["a"].busy = true
	m.pendingClose = true

	_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyCtrlC})
	if len(f.interrupted) != 1 {
		t.Fatalf("Ctrl+C during a pending close must interrupt the running turn: %+v", f.interrupted)
	}
	if cmd != nil {
		t.Fatal("Ctrl+C during a pending close on a busy turn must not quit")
	}
}

func TestCtrlCInterruptsATurnFromTheSearchOverlay(t *testing.T) {
	f := &fakeBackend{sessions: []contracts.SessionInfo{{Name: "a", ChannelID: "a"}}}
	m := startedModel(f)
	m.ensureTab("a")
	m.active = "a"
	m.ready = true
	m.tabs["a"].busy = true
	m.openSearch()

	_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyCtrlC})
	if len(f.interrupted) != 1 {
		t.Fatalf("Ctrl+C in the search overlay must interrupt the running turn: %+v", f.interrupted)
	}
	if cmd != nil {
		t.Fatal("Ctrl+C in the search overlay during a turn must not quit")
	}
}
