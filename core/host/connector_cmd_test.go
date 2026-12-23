//go:build !windows

package host

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/connectors"
	"github.com/Herrscherd/herrscher/core/connectors/connectorstest"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

type connRig struct {
	escalationRig

	fake         *connectorstest.Fake
	stopServing  context.CancelFunc
	served       commandAcceptor
	catalog      connectors.Catalog
	worktree     string
	hub          *hub
	eventSockets *eventSocket
	gateway      *operatorGateway
	partDir      string
}

func newConnRig(t *testing.T, entry connectors.Instance) connRig {
	t.Helper()
	return newConnRigClassed(t, entry, pluginWritesAllow, nil)
}

func newConnRigClassed(t *testing.T, entry connectors.Instance, policy pluginWrites, kinds map[string]bool) connRig {
	t.Helper()
	fake := connectorstest.New(t, "alpha")
	rig := newConnectorRigClassed(t, fake.Connector(), entry, state.LocalPersonID, policy, kinds)
	rig.fake = fake
	return rig
}

func newConnectorRig(t *testing.T, connector *contracts.Connector, entry connectors.Instance) connRig {
	t.Helper()
	return newConnectorRigOwnedBy(t, connector, entry, state.LocalPersonID)
}

func newConnectorRigOwnedBy(t *testing.T, connector *contracts.Connector, entry connectors.Instance, person string) connRig {
	t.Helper()
	return newConnectorRigClassed(t, connector, entry, person, pluginWritesAllow, nil)
}

func newConnectorRigClassed(t *testing.T, connector *contracts.Connector, entry connectors.Instance, person string, policy pluginWrites, kinds map[string]bool) connRig {
	t.Helper()
	partDir := t.TempDir()
	st, err := state.LoadState(filepath.Join(partDir, "state.json"))
	if err != nil {
		t.Fatalf("LoadState: %v", err)
	}
	worktree := t.TempDir()
	if person != state.LocalPersonID {
		if err = st.AddPerson(state.Person{ID: person, Name: person}); err != nil {
			t.Fatalf("AddPerson: %v", err)
		}
	}
	if err = st.AddSessionInSlot(state.Session{Name: "s1", Agent: "agent-a", Worktree: worktree, Person: person}, nil); err != nil {
		t.Fatalf("AddSession: %v", err)
	}
	catalog := connectors.Open(partDir, connector.Family())
	if err = catalog.Add(t.Context(), entry, nil, ""); err != nil {
		t.Fatalf("Add: %v", err)
	}
	reg := cli.NewRegistry(clitext.NewMessages())
	approvalTab := newApprovalTableWithNoMountedLeaf(io.Discard).withRules(st)
	sessionTab := newSessionTable(newHostMessages(), clitext.NewMessages(), nil, nil)
	if err = mountApproveFamily(reg, newHostMessages(), clitext.NewMessages(), fixedLanguage(i18n.English), io.Discard, st, nil, approvalTab, sessionTab, nil); err != nil {
		t.Fatalf("mountApproveFamily: %v", err)
	}
	notices := &noticeSlot{}
	hosted := newConnectorHost(newHostMessages(), clitext.NewMessages(), fixedLanguage(i18n.English), st, partDir, notices, []*contracts.Connector{connector})
	hosted.register(reg)
	journal := newEventJournal()
	watch, err := sessionWatchNode(newHostMessages(), st, journal)
	if err != nil {
		t.Fatal(err)
	}
	if err := mountSessionFamily(reg, watch); err != nil {
		t.Fatal(err)
	}
	eventSockets := newJournaledEventSocket(journal)
	desk := newApprovalDesk(newHostMessages(), fixedLanguage(i18n.English), io.Discard, st, nil, approvalTab, sessionTab)
	events := &eventLog{}
	journaled := func(session string, event contracts.Event) {
		events.publish(session, event)
		eventSockets.Publish(session, event)
	}
	gateway := &operatorGateway{}
	sessionTab.register("s1", startedSessionDriver(t, "s1", []contracts.GatewaySet{{Gateway: contracts.Degrade(gateway)}}))
	classOf := verbClasses(hosted, policy, func(family string) bool { return kinds[family] }, reg.ReadOnly)
	h := testHub(t, &hub{messages: newHostMessages(), cliMessages: clitext.NewMessages(), warnings: io.Discard, st: st, reg: reg, desk: desk, partDir: partDir, live: make(map[string]liveSession), eventPublisher: journaled, sessions: sessionTab, connectors: hosted, classOf: classOf, contributedKinds: kinds, selfRestarts: newSelfRestarts(st)})
	notices.bind(h.announce)
	notices.bindOperator(h.operatorChannel())
	socket := testSocketPath(t, "s1.sock")
	ctx, cancel := context.WithCancel(t.Context())
	t.Cleanup(cancel)
	served := acceptCommands(ctx, openTestCommandSocket(ctx, t, isolatedRuntimeDir(t), socket), asSession{disp: h, session: "s1", lang: h.sessionLanguageSource("s1"), messages: clitext.NewMessages()}, defaultCommandReadTimeout, serverJoinBudget, func(budget time.Duration) {
		t.Errorf("command handler overran its join budget of %v", budget)
	})
	return connRig{
		escalationRig: escalationRig{store: st, approvals: approvalTab, sessions: sessionTab, socket: socket, events: events},
		catalog:       catalog,
		worktree:      worktree,
		hub:           h,
		eventSockets:  eventSockets,
		gateway:       gateway,
		partDir:       partDir,
		stopServing:   cancel,
		served:        served,
	}
}

type operatorGateway struct {
	plainGateway

	private        []string
	withdrawn      []contracts.MessageID
	withdrawFails  int
	beforeSend     func()
	beforeWithdraw func()
}

type plainGateway struct {
	mu      sync.Mutex
	posts   []string
	emitted []string
	changed chan struct{}
}

func (g *plainGateway) signalLocked() {
	if g.changed == nil {
		g.changed = make(chan struct{}, 1)
	}
	select {
	case g.changed <- struct{}{}:
	default:
	}
}

func (g *plainGateway) changes() chan struct{} {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.changed == nil {
		g.changed = make(chan struct{}, 1)
	}
	return g.changed
}

type ledgerWatch struct {
	mu      sync.Mutex
	written string
	changed chan struct{}
}

func watchLedgerWrites(rig connRig) *ledgerWatch {
	verbs := rig.hub.connectors.families["alpha"]
	watch := &ledgerWatch{changed: make(chan struct{}, 1)}
	write := verbs.ledger.write
	verbs.ledger.write = func(path string, raw []byte, mode os.FileMode) error {
		if err := write(path, raw, mode); err != nil {
			return err
		}
		watch.mu.Lock()
		watch.written += string(raw)
		watch.mu.Unlock()
		select {
		case watch.changed <- struct{}{}:
		default:
		}
		return nil
	}
	return watch
}

func (w *ledgerWatch) linkNoted() func() bool {
	return func() bool {
		w.mu.Lock()
		defer w.mu.Unlock()
		return strings.Contains(w.written, "private-1")
	}
}

func (g *operatorGateway) PostNoticeForOperator(_ context.Context, conv contracts.Conversation, _ i18n.Language, notice contracts.Notice) (contracts.MessageID, error) {
	if g.beforeSend != nil {
		g.beforeSend()
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	g.private = append(g.private, conv.Gateway+": "+noticeTrace(notice))
	g.signalLocked()
	return contracts.MessageID("private-" + strconv.Itoa(len(g.private))), nil
}

func noticeTrace(notice contracts.Notice) string {
	for _, arg := range notice.Args {
		if link, ok := arg.Value().(string); ok && arg.Name() == "Link" {
			return link
		}
	}
	text, err := contracts.NewRenderer().Render(i18n.English, notice)
	if err != nil {
		return notice.Code.Key()
	}
	return text
}

func (g *operatorGateway) WithdrawForOperator(_ context.Context, _ contracts.Conversation, msg contracts.MessageID) error {
	if g.beforeWithdraw != nil {
		g.beforeWithdraw()
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	g.withdrawn = append(g.withdrawn, msg)
	if g.withdrawFails > 0 {
		g.withdrawFails--
		return errWithdrawRefused
	}
	return nil
}

var errWithdrawRefused = errors.New("the platform refused the deletion")

func (g *operatorGateway) operatorPosts() ([]string, []contracts.MessageID) {
	g.mu.Lock()
	defer g.mu.Unlock()
	return slices.Clone(g.private), slices.Clone(g.withdrawn)
}

func (g *plainGateway) Manifest() contracts.Manifest {
	return contracts.Manifest{Kind: "chat"}
}

func (g *plainGateway) Post(_ context.Context, conv contracts.Conversation, text string) (contracts.MessageID, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.posts = append(g.posts, conv.Gateway+": "+text)
	g.signalLocked()
	return "", nil
}

func (g *plainGateway) Notify(_ context.Context, conv contracts.Conversation, _ i18n.Language, notice contracts.Notice) (contracts.MessageID, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.posts = append(g.posts, conv.Gateway+": "+noticeTrace(notice))
	g.signalLocked()
	return contracts.MessageID("notice-" + strconv.Itoa(len(g.posts))), nil
}

func (g *plainGateway) Reply(context.Context, contracts.Conversation, contracts.MessageID, string) (contracts.MessageID, error) {
	return "", nil
}

func (g *plainGateway) React(context.Context, contracts.Conversation, contracts.MessageID, string) error {
	return nil
}

func (g *plainGateway) Menu(context.Context, contracts.Conversation, contracts.MessageID, string, []contracts.Choice) error {
	return nil
}

func (g *plainGateway) EmitTo(_ contracts.Conversation, event contracts.Event) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.emitted = append(g.emitted, event.Text)
	g.signalLocked()
}

func (g *plainGateway) received() []string {
	g.mu.Lock()
	defer g.mu.Unlock()
	return append(slices.Clone(g.posts), g.emitted...)
}

func (g *operatorGateway) received() []string {
	private, _ := g.operatorPosts()
	return append(g.plainGateway.received(), private...)
}

func (r connRig) journal(t *testing.T) []connectors.Entry {
	t.Helper()
	log, err := r.catalog.Journal().Read(connectors.Filter{}, 0)
	if err != nil {
		t.Fatal(err)
	}
	return log.Entries
}

func TestASessionReadsADriveItsAgentMayRead(t *testing.T) {
	rig := newConnRig(t, connectors.Instance{Name: "bravo", Kind: connectorstest.KindLinked, Folders: []string{"projet-a"}, Agents: map[string]connectors.Access{"agent-a": connectors.AccessRead}})
	rig.fake.Put(t, "bravo", "projet-a/notes.md", "hello from the alpha")

	out, err := rig.dispatch(t, "alpha", "read", "bravo", "projet-a/notes.md")
	if err != nil || !strings.Contains(out, "hello from the alpha") {
		t.Fatalf("alpha read = %q, %v", out, err)
	}
	listed, err := rig.dispatch(t, "alpha", "list")
	if err != nil || !strings.Contains(listed, "bravo") || !strings.Contains(listed, "read") {
		t.Fatalf("alpha list = %q, %v", listed, err)
	}
	if pending := pendingApprovals(rig.approvals, nil); len(pending) != 0 {
		t.Fatalf("a read asked the operator: %+v", pending)
	}
	if entries := rig.journal(t); len(entries) != 1 || entries[0].Agent != "agent-a" || entries[0].Session != "s1" || entries[0].Op != connectors.Op("read") {
		t.Fatalf("journal = %+v, want the read of s1 as agent-a", entries)
	}
	if notices := rig.events.all(); len(notices) != 0 {
		t.Fatalf("a read was announced: %v", notices)
	}
}

func TestASessionWithoutAccessIsRefusedWithoutAQuestion(t *testing.T) {
	rig := newConnRig(t, connectors.Instance{Name: "bravo", Kind: connectorstest.KindLinked, Agents: map[string]connectors.Access{"agent-a": connectors.AccessRead}, Default: connectors.AccessNone})
	rig.fake.Put(t, "bravo", "a.md", "x")
	if err := os.WriteFile(filepath.Join(rig.worktree, "out.md"), []byte("y"), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := rig.refusalWithoutAQuestion(t, "alpha", "write", "bravo", "a.md", "--from", "out.md"); !strings.Contains(err.Error(), "write") {
		t.Fatalf("a write without write access: err = %v, want a refusal", err)
	}
	if pending := pendingApprovals(rig.approvals, nil); len(pending) != 0 {
		t.Fatalf("the operator was asked about a write the agent may not make: %+v", pending)
	}
	if got := rig.fake.Get(t, "bravo", "a.md"); got != "x" {
		t.Fatalf("the remote file changed to %q", got)
	}
	entries := rig.journal(t)
	if len(entries) != 1 || entries[0].Outcome != connectors.OutcomeRefused || entries[0].Op != connectors.Op("write") {
		t.Fatalf("journal = %+v, want one refused write", entries)
	}
}

func TestAMemberWhoNamesNoInstanceIsToldWhyTheVerbFails(t *testing.T) {
	rig := newConnRig(t, connectors.Instance{Name: "bravo", Kind: connectorstest.KindLinked, Default: connectors.AccessRead})
	device := authz.DevicePrefix + "phone"
	if err := rig.store.AddPerson(state.Person{ID: "alice", Identities: []string{device}}); err != nil {
		t.Fatal(err)
	}
	if _, err := rig.store.SetRole(device, "member", ""); err != nil {
		t.Fatal(err)
	}
	ctx := withIdentityPrincipal(t.Context(), authz.Principal{ID: device})
	path := []string{"alpha", "read"}
	verbs, isConnector := rig.hub.connectors.of(path)
	if !isConnector {
		t.Fatal("alpha read is not a connector verb")
	}
	spec, ok := verbs.operationOf(path)
	if !ok {
		t.Fatal("alpha read declares no operation")
	}
	_, err := verbs.runOperation(ctx, spec, contracts.Input{})
	if err == nil || !strings.Contains(err.Error(), "name an instance") {
		t.Fatalf("alpha read without an instance name = %v, want the instance reason", err)
	}
}

func (r connRig) answerWrite(t *testing.T, argv []string, answer approvalAnswer) error {
	t.Helper()
	done := r.dispatchAsync(t, argv)
	pending := onlyPending(t, r.approvals)
	if pending.Tool != approval.VerbTool || pending.Subject != strings.Join(argv, " ") {
		t.Fatalf("pending = %+v, want the write asked as Herrscher(%s)", pending, strings.Join(argv, " "))
	}
	if !settleApproval(r.approvals, pending.ID, answer) {
		t.Fatal("the question vanished before the operator answered")
	}
	return <-done
}

func (r connRig) writeSource(t *testing.T, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(r.worktree, "out.md"), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func newWriterRig(t *testing.T) connRig {
	t.Helper()
	return newConnRig(t, connectors.Instance{Name: "bravo", Kind: connectorstest.KindLinked, Folders: []string{"projet-a"}, Agents: map[string]connectors.Access{"agent-a": connectors.AccessWrite}})
}

func TestTheAlwaysRulePassesTheSameWriteWithoutAskingAgain(t *testing.T) {
	rig := newWriterRig(t)
	argv := []string{"alpha", "write", "bravo", "projet-a/report.md", "--from", "out.md"}
	rig.writeSource(t, "first")

	if err := rig.answerWrite(t, argv, approvalAnswer{scope: scopeAlways}); err != nil {
		t.Fatalf("the approved write failed: %v", err)
	}
	if got := rig.fake.Get(t, "bravo", "projet-a/report.md"); got != "first" {
		t.Fatalf("remote = %q, want first", got)
	}
	rig.writeSource(t, "second")
	if out, err := rig.dispatch(t, argv...); err != nil {
		t.Fatalf("the write the always rule covers failed: %q, %v", out, err)
	}
	if got := rig.fake.Get(t, "bravo", "projet-a/report.md"); got != "second" {
		t.Fatalf("remote = %q, want second", got)
	}
	if rules := rig.store.ApprovalRules(); len(rules) != 1 || !strings.Contains(rules[0], strings.Join(argv, " ")) {
		t.Fatalf("rules = %v, want the exact write", rules)
	}
	if entries := rig.journal(t); len(entries) != 2 || entries[0].Op != connectors.Op("write") || entries[1].Outcome != connectors.OutcomeDone {
		t.Fatalf("journal = %+v, want the two writes", entries)
	}
}

func TestAWriteToAnotherFileIsAskedAgainAndARefusalSendsNothing(t *testing.T) {
	rig := newWriterRig(t)
	rig.writeSource(t, "report")
	if err := rig.answerWrite(t, []string{"alpha", "write", "bravo", "projet-a/report.md", "--from", "out.md"}, approvalAnswer{scope: scopeAlways}); err != nil {
		t.Fatalf("the approved write failed: %v", err)
	}

	if err := rig.answerWrite(t, []string{"alpha", "write", "bravo", "projet-a/other.md", "--from", "out.md"}, approvalAnswer{scope: scopeDeny}); err == nil {
		t.Fatal("a refused write ran")
	}
	if got := rig.fake.Get(t, "bravo", "projet-a/other.md"); got != "" {
		t.Fatalf("the refused write reached the remote: %q", got)
	}
}

func (r connRig) refusedWithoutAQuestion(t *testing.T, argv ...string) {
	t.Helper()
	if err := r.refusalWithoutAQuestion(t, argv...); err == nil {
		t.Fatalf("%v ran, want a refusal", argv)
	}
}

func TestAWriteNamedTwiceIsRefusedBeforeAnyQuestion(t *testing.T) {
	rig := newWriterRig(t)
	rig.writeSource(t, "x")
	for _, argv := range [][]string{
		{"alpha", "write", "bravo", "projet-a/ok.md", "--path", "projet-b/secret.md", "--from", "out.md"},
		{"alpha", "write", "bravo", "projet-a/ok.md", "--alpha", "prod", "--path", "bucket/x", "--from", "out.md"},
		{"alpha", "write", "--alpha", "bravo", "bravo", "projet-a/ok.md", "--from", "out.md"},
		{"alpha", "write", "bravo", "projet-a/ok.md", "extra", "--from", "out.md"},
	} {
		rig.refusedWithoutAQuestion(t, argv...)
	}
	for _, path := range []string{"projet-b/secret.md", "projet-a/ok.md", "bucket/x"} {
		if got := rig.fake.Get(t, "bravo", path); got != "" {
			t.Fatalf("%s reached the remote: %q", path, got)
		}
	}
}

func TestAWriteIsAskedUnderOneSubjectWhateverItsForm(t *testing.T) {
	rig := newWriterRig(t)
	rig.writeSource(t, "x")
	done := rig.dispatchAsync(t, []string{"alpha", "write", "--alpha=bravo", "--from=out.md", "--path=projet-a/ok.md"})
	pending := onlyPending(t, rig.approvals)
	if want := "alpha write bravo projet-a/ok.md --from out.md"; pending.Subject != want {
		t.Fatalf("subject = %q, want %q", pending.Subject, want)
	}
	answerApproval(rig.approvals, pending.ID, approval.Allow)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

func TestAFolderRuleCoversTheFolderAndNothingElse(t *testing.T) {
	rig := newConnRig(t, connectors.Instance{Name: "bravo", Kind: connectorstest.KindLinked, Agents: map[string]connectors.Access{"agent-a": connectors.AccessWrite}})
	rig.writeSource(t, "x")
	if err := rig.store.AddApprovalRule("allow Herrscher(alpha write bravo projet-a/*)"); err != nil {
		t.Fatal(err)
	}
	if _, err := rig.dispatch(t, "alpha", "write", "--path", "projet-a/a.md", "--alpha", "bravo", "--from", "out.md"); err != nil {
		t.Fatalf("the folder rule did not cover its folder: %v", err)
	}
	if got := rig.fake.Get(t, "bravo", "projet-a/a.md"); got != "x" {
		t.Fatalf("remote = %q", got)
	}
	if err := rig.answerWrite(t, []string{"alpha", "write", "bravo", "projet-b/secret.md", "--from", "out.md"}, approvalAnswer{scope: scopeDeny}); err == nil {
		t.Fatal("a write outside the ruled folder ran")
	}
}

func TestAPathOutsideTheFoldersIsRefusedBeforeAnyQuestion(t *testing.T) {
	rig := newWriterRig(t)
	rig.writeSource(t, "x")
	rig.refusedWithoutAQuestion(t, "alpha", "write", "bravo", "Private/a.md", "--from", "out.md")
	rig.refusedWithoutAQuestion(t, "alpha", "write", "bravo", "projet-a/../Private/a.md", "--from", "out.md")
	rig.refusedWithoutAQuestion(t, "alpha", "write", "bravo", "projet-a/a.md", "--from", ".git/config")
}

func TestAReadNeverReplacesTheApprovalHook(t *testing.T) {
	declareWorkspaceBackend(t)
	rig := newConnRig(t, connectors.Instance{Name: "bravo", Kind: connectorstest.KindLinked, Agents: map[string]connectors.Access{"agent-a": connectors.AccessRead}})
	rig.fake.Put(t, "bravo", "hook.json", `{"hooks":{}}`)
	for _, dest := range []string{".banyan/settings.local.json", ".git", ".cedar/config.toml", ".pine/hooks/x.json", ".cypress/mcp.json", ".mcp.json", ".herrscher/x", "AGENTS.md"} {
		rig.refusedWithoutAQuestion(t, "alpha", "read", "bravo", "hook.json", "--to", dest)
	}
	entries, err := os.ReadDir(rig.worktree)
	if err != nil || len(entries) != 0 {
		t.Fatalf("the worktree holds %v, %v, want nothing", entries, err)
	}
}

func TestASessionNeverGrantsDriveAccessEvenAsSteward(t *testing.T) {
	rig := newConnRig(t, connectors.Instance{Name: "bravo", Kind: connectorstest.KindLinked})
	for _, steward := range []bool{false, true} {
		if steward {
			if _, err := rig.store.SetRole("session:s1", "steward", ""); err != nil {
				t.Fatal(err)
			}
		}
		rig.refusedWithoutAQuestion(t, "alpha", "grant", "bravo", "--agent", "agent-a", "--access", "write")
	}
	entry, err := rig.catalog.Find("bravo")
	if err != nil || entry.AccessOf("agent-a") != connectors.AccessNone {
		t.Fatalf("access = %v, %v, want none", entry.AccessOf("agent-a"), err)
	}
}

func TestASessionRefusesARoleTableThatGrantsItAHumanOrUnknownRole(t *testing.T) {
	for _, role := range []string{"owner", "operator", "bogus"} {
		t.Run(role, func(t *testing.T) {
			rig := newConnRig(t, connectors.Instance{Name: "bravo", Kind: connectorstest.KindLinked})
			session := authz.SessionPrincipal("s1")
			if _, err := rig.store.SetRole(session.ID, role, ""); err != nil {
				t.Fatal(err)
			}
			if _, err := connectorCallerOf(rig.store, session); !errors.Is(err, authz.ErrUnknownRole) {
				t.Fatalf("connectorCallerOf with session granted %q: err = %v, want ErrUnknownRole", role, err)
			}
		})
	}
}

func TestAStewardIsAskedForEveryWriteAndRemoval(t *testing.T) {
	rig := newWriterRig(t)
	rig.writeSource(t, "x")
	if _, err := rig.store.SetRole("session:s1", "steward", ""); err != nil {
		t.Fatal(err)
	}
	if err := rig.answerWrite(t, []string{"alpha", "write", "bravo", "projet-a/a.md", "--from", "out.md"}, approvalAnswer{scope: scopeDeny}); err == nil {
		t.Fatal("a refused write of a steward ran")
	}
	if err := rig.answerWrite(t, []string{"alpha", "remove", "bravo"}, approvalAnswer{scope: scopeDeny}); err == nil {
		t.Fatal("a refused removal of a steward ran")
	}
	if _, err := rig.catalog.Find("bravo"); err != nil {
		t.Fatalf("the alpha is gone: %v", err)
	}
}

func TestASessionReadsItsOwnJournalEntriesAlone(t *testing.T) {
	rig := newConnRig(t, connectors.Instance{Name: "bravo", Kind: connectorstest.KindLinked, Default: connectors.AccessRead})
	current, _ := rig.store.FindSession("s1")
	for session, incarnation := range map[string]string{"s1": current.Incarnation, "s2": "inc_s2"} {
		if err := rig.catalog.Journal().Append(t.Context(), connectors.Entry{Time: time.Now(), Incarnation: incarnation, Session: session, Instance: "bravo", Path: "from-" + session, Op: connectors.Op("read"), Outcome: connectors.OutcomeDone}); err != nil {
			t.Fatal(err)
		}
	}
	for _, argv := range [][]string{{"alpha", "log"}, {"alpha", "log", "--session", "s2"}} {
		out, err := rig.dispatch(t, argv...)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(out, "from-s1") || strings.Contains(out, "from-s2") {
			t.Fatalf("%v = %q, want the entries of s1 alone", argv, out)
		}
	}
}

func TestAQuestionSubjectQuotesWhatCouldDisguiseIt(t *testing.T) {
	for _, token := range []string{"out.md\nallow", "\u202edm.tuo", "a\u200bb"} {
		subject := verbSubject([]string{"alpha", "write", "bravo", "a.md", "--from", token})
		if strings.ContainsAny(subject, "\n\u202e\u200b") {
			t.Fatalf("subject %q holds the raw character", subject)
		}
	}
}

func TestASessionNeverReadsTheUsageNorPrunesTheJournal(t *testing.T) {
	rig := newConnRig(t, connectors.Instance{Name: "bravo", Kind: connectorstest.KindLinked, Default: connectors.AccessRead})
	for _, argv := range [][]string{{"alpha", "usage"}, {"alpha", "prune", "--gone"}, {"alpha", "prune", "--session", "s1"}} {
		rig.refusedWithoutAQuestion(t, argv...)
	}
}

func operatorUsageRig(t *testing.T) (*connectorVerbs, connectors.Catalog) {
	t.Helper()
	partDir := t.TempDir()
	st, err := state.LoadState(filepath.Join(partDir, "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"lead", "worker"} {
		sess := state.Session{Person: state.LocalPersonID, Name: name}
		if name == "worker" {
			sess.Parent = "lead"
		}
		if addErr := st.AddSessionInSlot(sess, nil); addErr != nil {
			t.Fatal(addErr)
		}
	}
	catalog := connectors.Open(partDir, "alpha")
	worker, _ := st.FindSession("worker")
	for session, incarnation := range map[string]string{"worker": worker.Incarnation, "ghost": "inc_ghost"} {
		entry := connectors.Entry{Time: time.Now(), Incarnation: incarnation, Session: session, Instance: "bravo", Path: "from-" + session, Op: connectors.Op("read"), Outcome: connectors.OutcomeDone}
		if appendErr := catalog.Journal().Append(t.Context(), entry); appendErr != nil {
			t.Fatal(appendErr)
		}
	}
	return newConnectorVerbs(newHostMessages(), clitext.NewMessages(), fixedLanguage(i18n.English), st, partDir, &noticeSlot{}, connectorstest.New(t, "alpha").Connector()), catalog
}

func resultText(t *testing.T, res contracts.Result, err error) string {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
	out, textErr := cli.Render(clitext.NewMessages(), res, nil, false, i18n.English)
	if textErr != nil {
		t.Fatal(textErr)
	}
	return out
}

func TestTheOperatorSeesTheJournalUsage(t *testing.T) {
	verbs, _ := operatorUsageRig(t)
	res, err := verbs.usage(WithLocalOperator(t.Context()), contracts.Input{})
	out := resultText(t, res, err)
	for _, want := range []string{"worker  lead", "unknown", "tree lead:", "in all:"} {
		if !strings.Contains(out, want) {
			t.Errorf("usage %q lacks %q", out, want)
		}
	}
}

func TestTheOperatorPrunesTheSessionsGone(t *testing.T) {
	verbs, catalog := operatorUsageRig(t)
	ctx := WithLocalOperator(t.Context())
	if _, err := verbs.prune(ctx, contracts.Input{Args: make(map[string]string)}); !errors.Is(err, errConnectorPruneTarget) {
		t.Fatalf("a prune naming nothing: err = %v", err)
	}
	res, err := verbs.prune(ctx, contracts.Input{Args: map[string]string{paramConnectorGone: "true"}})
	out := resultText(t, res, err)
	if !strings.Contains(out, "1 journal file removed") {
		t.Fatalf("prune = %q", out)
	}
	log, readErr := catalog.Journal().Read(connectors.Filter{}, 0)
	if readErr != nil {
		t.Fatal(readErr)
	}
	paths := make([]string, 0, len(log.Entries))
	for _, entry := range log.Entries {
		paths = append(paths, entry.Path)
	}
	if slices.Contains(paths, "from-ghost") || !slices.Contains(paths, "from-worker") {
		t.Fatalf("journal paths = %v, want the ghost pruned and the worker kept", paths)
	}
}

func TestASessionReusingANameSeesNothingOfThePreviousHolder(t *testing.T) {
	rig := newConnRig(t, connectors.Instance{Name: "bravo", Kind: connectorstest.KindLinked, Default: connectors.AccessRead})
	current, ok := rig.store.FindSession("s1")
	if !ok || current.Incarnation == "" {
		t.Fatalf("s1 has no incarnation: %+v", current)
	}
	earlier := connectors.Entry{Time: time.Now(), Incarnation: "inc_the_earlier_s1", Session: "s1", Instance: "payroll", Path: "salaries.xlsx", Op: connectors.Op("read"), Outcome: connectors.OutcomeDone}
	if err := rig.catalog.Journal().Append(t.Context(), earlier); err != nil {
		t.Fatal(err)
	}
	for _, argv := range [][]string{{"alpha", "log"}, {"alpha", "log", "--session", "s1"}, {"alpha", "log", "--alpha", "payroll"}} {
		out, err := rig.dispatch(t, argv...)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(out, "salaries") || strings.Contains(out, "payroll") {
			t.Fatalf("%v showed the earlier s1's journal: %q", argv, out)
		}
	}
}

func TestNoVerbPrintsTheSecretOfAKeyedInstance(t *testing.T) {
	rig := newConnRig(t, connectors.Instance{Name: "other", Kind: connectorstest.KindLinked})
	secret, err := contracts.NewConnectorSecret("ya29.leak")
	if err != nil {
		t.Fatal(err)
	}
	service := connectorService(rig.partDir, rig.store, rig.fake.Connector())
	keyed := connectors.Instance{Name: "bravo", Kind: connectorstest.KindKeyed, Default: connectors.AccessRead, Settings: map[string]string{"region": "eu-leak"}}
	if err := service.Add(t.Context(), keyed, map[string]contracts.ConnectorSecret{"secret": secret}); err != nil {
		t.Fatal(err)
	}
	rig.fake.Put(t, "bravo", "a.md", "x")
	for _, argv := range [][]string{{"alpha", "list"}, {"alpha", "list", "--json"}, {"alpha", "ls", "bravo"}, {"alpha", "ls", "bravo", "--json"}, {"alpha", "read", "bravo", "a.md"}, {"alpha", "log"}} {
		out, err := rig.dispatch(t, argv...)
		if err != nil {
			t.Fatalf("%v: %v", argv, err)
		}
		if strings.Contains(out, "leak") {
			t.Fatalf("%v printed a secret or a setting: %q", argv, out)
		}
	}
	if lent := rig.fake.Lent(); len(lent) == 0 || lent[0] != "ya29.leak" {
		t.Fatalf("the plugin was lent %q, want the secret", lent)
	}
}

func TestAFileCopyNeedsASessionOrTheOperatorsTerminal(t *testing.T) {
	fake := connectorstest.New(t, "alpha")
	partDir := t.TempDir()
	catalog := connectors.Open(partDir, "alpha")
	if err := catalog.Add(t.Context(), connectors.Instance{Name: "bravo", Kind: connectorstest.KindLinked}, nil, ""); err != nil {
		t.Fatal(err)
	}
	fake.Put(t, "bravo", "a.md", "x")
	verbs := newConnectorVerbs(newHostMessages(), clitext.NewMessages(), fixedLanguage(i18n.English), nil, partDir, &noticeSlot{}, fake.Connector())
	read, _ := verbs.connector().Operation("read")
	dest := filepath.Join(t.TempDir(), "copy")
	input := contracts.Input{Args: map[string]string{"to": dest}, Rest: []string{"bravo", "a.md"}}
	for name, ctx := range map[string]context.Context{"no principal": t.Context(), "a gateway human": contracts.WithPrincipal(t.Context(), "chat:42")} {
		if _, err := verbs.runOperation(ctx, read, input); !errors.Is(err, errConnectorLocalForbidden) {
			t.Errorf("%s: err = %v, want errConnectorLocalForbidden", name, err)
		}
	}
	if _, err := verbs.runOperation(WithLocalOperator(t.Context()), read, input); err != nil {
		t.Fatalf("the operator's terminal: %v", err)
	}
	if raw, err := os.ReadFile(dest); err != nil || string(raw) != "x" {
		t.Fatalf("copy = %q, %v", raw, err)
	}
}

func TestTheConnectorCheckDegradesOnlyWhenAnInstanceNeedsItsCommand(t *testing.T) {
	partDir := t.TempDir()
	fake := connectorstest.New(t, "alpha")
	fake.BreakTool()
	service := connectorService(partDir, nil, fake.Connector())
	report, facts := connectorProbe(service).Run(t.Context(), false)
	if report.State != contracts.HealthOK || facts.Connector == nil || facts.Connector.Count != 0 || facts.Connector.Version != "" || facts.Connector.Name != "alphas" {
		t.Fatalf("no instance and no command: %+v, %+v, want ok", report, facts.Connector)
	}
	if err := service.Catalog().Add(t.Context(), connectors.Instance{Name: "bravo", Kind: connectorstest.KindLinked}, nil, ""); err != nil {
		t.Fatal(err)
	}
	report, facts = connectorProbe(service).Run(t.Context(), false)
	if report.State != contracts.HealthDegraded || facts.Connector.Count != 1 || facts.Connector.Remedy != "fake.remedy" {
		t.Fatalf("an instance and no command: %+v, %+v, want degraded with the remedy", report, facts.Connector)
	}
	report, facts = connectorProbe(connectorService(partDir, nil, connectorstest.New(t, "alpha").Connector())).Run(t.Context(), false)
	if report.State != contracts.HealthOK || facts.Connector.Version != connectorstest.Version {
		t.Fatalf("an instance and its command: %+v, %+v, want ok with the version", report, facts.Connector)
	}
}

func TestAListingCutShortSaysSoAndItsJSONStaysTheEntries(t *testing.T) {
	rig := newConnRig(t, connectors.Instance{Name: "bravo", Kind: connectorstest.KindLinked, Default: connectors.AccessRead})
	for _, name := range []string{"a.md", "b.md", "c.md", "d.md"} {
		rig.fake.Put(t, "bravo", name, "x")
	}
	whole, err := rig.dispatch(t, "alpha", "ls", "bravo")
	if err != nil || strings.Contains(whole, connectorstest.Truncated) {
		t.Fatalf("a whole listing = %q, %v, want no notice", whole, err)
	}
	rig.fake.CapListings(3)
	cut, err := rig.dispatch(t, "alpha", "ls", "bravo")
	if err != nil || !strings.HasSuffix(cut, "c.md\n"+connectorstest.Truncated) || strings.Contains(cut, "d.md") {
		t.Fatalf("a listing cut short = %q, %v, want three entries and the notice", cut, err)
	}
	raw, err := rig.dispatch(t, "alpha", "ls", "bravo", "--json")
	if err != nil || strings.Contains(raw, "truncated") || !strings.HasPrefix(raw, "[") {
		t.Fatalf("alpha ls --json = %q, %v, want the entries alone", raw, err)
	}
}

func TestTheLogShowsEveryPathOfACallWhole(t *testing.T) {
	entry := connectors.Entry{Time: time.Now(), Instance: "bravo", Path: "a.md", Paths: []string{"a.md", "Mon Archive/a.md"}, Op: "move", Outcome: connectors.OutcomeDone}
	line := journalLine(&entry, clitext.For(i18n.English))
	if !strings.Contains(line, `move bravo:a.md "Mon Archive/a.md"  done`) {
		t.Fatalf("log line = %q, want both paths, the one with a space quoted", line)
	}
}

func startedSessionDriver(t *testing.T, name string, gateways []contracts.GatewaySet) *sessionDriver {
	t.Helper()
	driver := newSessionDriver(newHostMessages(), clitext.NewMessages(), name, gateways, nil, nil, io.Discard)
	go driver.deliverNotices(t.Context())
	return driver
}

func TestTheJournalLineReadsItsReasonInTheOperatorLanguage(t *testing.T) {
	phrases := map[connectors.Reason]clitext.Key{
		connectors.ReasonRefused:            clitext.HostConnectorReasonRefused,
		connectors.ReasonOperatorOnly:       clitext.HostConnectorReasonOperatorOnly,
		connectors.ReasonOperatorOnlyParam:  clitext.HostConnectorReasonOperatorOnlyParam,
		connectors.ReasonJournalFull:        clitext.HostConnectorReasonJournalFull,
		connectors.ReasonFailed:             clitext.HostConnectorReasonFailed,
		connectors.ReasonCopyNotPlaced:      clitext.HostConnectorReasonCopyNotPlaced,
		connectors.ReasonPruned:             clitext.HostConnectorReasonPruned,
		connectors.ReasonPathNotUTF8:        clitext.HostConnectorReasonPathNotUTF8,
		connectors.ReasonPathControl:        clitext.HostConnectorReasonPathControl,
		connectors.ReasonPathInvisible:      clitext.HostConnectorReasonPathInvisible,
		connectors.ReasonUnknownOperation:   clitext.HostConnectorReasonUnknownOperation,
		connectors.ReasonLocalSymlink:       clitext.HostConnectorReasonLocalSymlink,
		connectors.ReasonLocalShortName:     clitext.HostConnectorReasonLocalShortName,
		connectors.ReasonLocalPathProtected: clitext.HostConnectorReasonLocalPathProtected,
		connectors.ReasonLocalPathOutside:   clitext.HostConnectorReasonLocalPathOutside,
	}
	for reason, key := range phrases {
		t.Run(string(reason), func(t *testing.T) {
			entry := connectors.Entry{Time: time.Now(), Instance: "bravo", Path: "a.md", Op: "read", Outcome: connectors.OutcomeFailed, Reason: reason, Count: 2}
			english := journalLine(&entry, clitext.For(i18n.English))
			french := journalLine(&entry, clitext.For(i18n.French))
			phrase, err := clitext.NewMessages().Text(i18n.French, key, journalReasonParams(&entry))
			if err != nil {
				t.Fatalf("French phrase: %v", err)
			}
			if !strings.HasSuffix(french, "  "+phrase) || french == english {
				t.Fatalf("French line = %q, want it to end with %q and not the English line %q", french, phrase, english)
			}
		})
	}
}

func TestTheJournalLineSeparatesTheReasonFromItsCause(t *testing.T) {
	entry := connectors.Entry{Time: time.Now(), Instance: "bravo", Path: "a.md", Op: "read", Outcome: connectors.OutcomeFailed, Reason: connectors.ReasonFailed, Cause: "disk full"}
	translator := clitext.For(i18n.French)
	want := translator.Text(clitext.HostConnectorReasonFailed, nil) + clitext.DetailOf(translator, "disk full")
	if line := journalLine(&entry, translator); !strings.HasSuffix(line, "  "+want) {
		t.Fatalf("line = %q, want it to end with %q", line, want)
	}
}
