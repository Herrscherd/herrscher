package host

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/approval/approvaldesk"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/connection"
	"github.com/Herrscherd/herrscher/core/internal/connection/relay"
	"github.com/Herrscherd/herrscher/core/internal/organisation"
	"github.com/Herrscherd/herrscher/core/internal/session/live"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/usage"
)

const shareTestConnection = "testbackend:work"

func shareTestStore(t *testing.T, connections ...string) *state.State {
	t.Helper()
	store := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	for _, person := range []string{authz.LocalPersonID, "ana"} {
		if err := store.AddPerson(organisation.Person{ID: person, Name: person, Identities: []string{person}}); err != nil {
			t.Fatal(err)
		}
	}
	declared := func() (map[string]bool, error) { return make(map[string]bool), nil }
	for _, connID := range connections {
		if err := store.AddDeclaredConnection(connID, "testbackend", authz.LocalPersonID, false, declared); err != nil {
			t.Fatal(err)
		}
	}
	return store
}

func putShareTest(t *testing.T, store *state.State, connID string, level contracts.Level) {
	t.Helper()
	declared := func() (map[string]bool, error) { return make(map[string]bool), nil }
	share := connection.Share{Connection: connID, Kind: connection.ShareToPerson, Target: "ana", Level: level, Origin: connection.ShareOriginCommand, GrantedBy: authz.LocalPersonID}
	if err := store.PutShare(share, declared); err != nil {
		t.Fatal(err)
	}
}

func neverActive(string) time.Time { return time.Time{} }

type accessRig struct {
	store    *state.State
	sessions *sessionTable
	access   *connection.Access
	now      time.Time
}

func accessOver(t *testing.T, store *state.State, sessions *sessionTable) *connection.Access {
	t.Helper()
	return newConnectionAccess(clitext.NewMessages(), store, connectionTestCatalog(t).over(store), sessions, neverActive, time.Now)
}

func newAccessRig(t *testing.T, store *state.State) *accessRig {
	t.Helper()
	return newAccessRigOver(store, connectionTestCatalog(t))
}

func newAccessRigOver(store *state.State, catalog connectionSources) *accessRig {
	rig := &accessRig{store: store, now: time.Date(2026, 12, 13, 9, 0, 0, 0, time.UTC)}
	rig.sessions = newSessionTable(clitext.NewMessages(), fixedLanguageSource(i18n.English), nil)
	rig.access = newConnectionAccess(clitext.NewMessages(), store, catalog.over(store), rig.sessions, neverActive, func() time.Time { return rig.now })
	return rig
}

func (r *accessRig) ask(t *testing.T, level contracts.Level) *connection.Question {
	t.Helper()
	if _, err := r.access.Hold(t.Context(), shareTestConnection, "ana", level); !errors.Is(err, connection.ErrAsked) {
		t.Fatalf("hold err = %v, want connection.ErrAsked", err)
	}
	return r.question(t)
}

func (r *accessRig) question(t *testing.T) *connection.Question {
	t.Helper()
	questions := r.pending()
	if len(questions) != 1 {
		t.Fatalf("pending questions = %d, want 1", len(questions))
	}
	return questions[0]
}

func (r *accessRig) pending() []*connection.Question {
	return r.access.Pending(WithLocalOperator(context.Background()), func(string) bool { return true })
}

func requireNoToken(t *testing.T, where, text string) {
	t.Helper()
	if strings.Contains(text, tokenSentinel) {
		t.Fatalf("%s carries the connection token", where)
	}
}

func TestAnAccessAnswerIsParsedOnlyWithItsPrefixAndAKnownWord(t *testing.T) {
	id, answer, ok := parseAccessPick(accessPickPrefix + "req1:always")
	if !ok || id != "req1" || answer != connection.AnswerAlways {
		t.Fatalf("parse = (%q, %v, %v), want (req1, always, true)", id, answer, ok)
	}
	for _, value := range []string{"req1:always", accessPickPrefix + "req1", accessPickPrefix + "req1:maybe"} {
		if _, _, ok := parseAccessPick(value); ok {
			t.Fatalf("parseAccessPick(%q) accepted", value)
		}
	}
}

func TestEveryChoiceOfAnAccessQuestionParsesBackToItsAnswer(t *testing.T) {
	choices := accessChoices("req1")
	answers := connection.Answers()
	if len(choices) != len(answers) {
		t.Fatalf("choices = %d, want %d", len(choices), len(answers))
	}
	for i, choice := range choices {
		if id, answer, ok := parseAccessPick(choice.Value); !ok || id != "req1" || answer != answers[i] {
			t.Fatalf("choice %q parses to (%q, %v, %v), want (req1, %v, true)", choice.Value, id, answer, ok, answers[i])
		}
	}
}

func TestAPickOnAnUnknownAccessQuestionHasNoPendingChoice(t *testing.T) {
	rig := newAccessRig(t, shareTestStore(t, shareTestConnection))
	for _, value := range []string{accessPickPrefix + "gone:once", accessPickPrefix + "gone:maybe"} {
		if err := answerAccessPick(WithLocalOperator(t.Context()), rig.access, value); !errors.Is(err, live.ErrNoPendingChoice) {
			t.Fatalf("pick %q err = %v, want live.ErrNoPendingChoice", value, err)
		}
	}
}

func TestApproveAllowAlwaysFromTheOwnerCreatesTheShare(t *testing.T) {
	rig := newAccessRig(t, shareTestStore(t, shareTestConnection))
	id := rig.ask(t, contracts.LevelRead).ID
	if err := answerAccessFromApprove(WithLocalOperator(t.Context()), rig.access, id, approvaldesk.Always); err != nil {
		t.Fatalf("approve allow --always: %v", err)
	}
	if _, found := rig.store.ShareOf(shareTestConnection, "ana"); !found {
		t.Fatal("approve allow --always created no share")
	}
}

func TestAnAccessQuestionHasNoSessionScope(t *testing.T) {
	rig := newAccessRig(t, shareTestStore(t, shareTestConnection))
	id := rig.ask(t, contracts.LevelRead).ID
	if err := answerAccessFromApprove(WithLocalOperator(t.Context()), rig.access, id, approvaldesk.ForSession); !errors.Is(err, errAccessSessionScope) {
		t.Fatalf("approve allow --session err = %v, want errAccessSessionScope", err)
	}
	if !rig.access.Asked(id) {
		t.Fatal("a refused scope closed the question")
	}
}

func TestAnAccessAnswerIsNotAHubPick(t *testing.T) {
	h := &hub{}
	if h.Pick("s1", accessPickPrefix+"req1:once") {
		t.Fatal("hub.Pick took an access answer")
	}
}

func TestADenyEndsTheLeasesThePersonAlreadyHolds(t *testing.T) {
	rig := newAccessRig(t, shareTestStore(t, shareTestConnection))
	proxy := relayTestProxy(t)
	rig.sessions.relay.Attach(proxy, nil)
	grantAna(t, proxy)
	id := rig.ask(t, contracts.LevelRead).ID

	if err := rig.access.Answer(principalCtx(t, authz.LocalPersonID), id, connection.AnswerDeny); err != nil {
		t.Fatalf("deny: %v", err)
	}
	if left := proxy.RevokePerson(shareTestConnection, "ana"); left != 0 {
		t.Fatalf("%d lease(s) survived a deny", left)
	}
}

func TestNoConnectionTokenReachesAnAccessQuestion(t *testing.T) {
	fx := isolateTokenTest(t)
	fx.declareWithToken(t, shareTestConnection)
	if err := fx.store.AddPerson(organisation.Person{ID: "ana", Name: "ana", Identities: []string{"ana"}}); err != nil {
		t.Fatal(err)
	}
	rig := newAccessRigOver(fx.store, fx.catalog)
	question := rig.ask(t, contracts.LevelRead)
	requireNoToken(t, "the question", strings.Join([]string{question.ID, question.Connection, question.Person, question.Session, question.Origin}, " "))

	entries := accessPending(WithLocalOperator(t.Context()), fx.store, rig.access, rig.now)
	if len(entries) != 1 {
		t.Fatalf("approve list entries = %d, want 1", len(entries))
	}
	requireNoToken(t, "the approve list", entries[0].ID+" "+entries[0].Session+" "+entries[0].Subject)

	reg := connectionTestRegistry(t, fx.store, fx.catalog, &relay.Hub{}, rig.access)
	reply, err := dispatchText(principalCtx(t, "ana"), reg, []string{nsConnection, "request", shareTestConnection})
	if err != nil {
		t.Fatalf("connection request: %v", err)
	}
	requireNoToken(t, "the connection request output", reply)
}

func TestBuildBackendGivesTheOnceGrantBackWhenTheBackendFailsToStart(t *testing.T) {
	fx := isolateTokenTest(t)
	if err := fx.tokens.Store(t.Context(), shareTestConnection, tokenSentinel); err != nil {
		t.Fatal(err)
	}
	rig := newAccessRig(t, shareTestStore(t, shareTestConnection))
	level := contracts.LevelAdmin
	id := rig.ask(t, level).ID
	if err := rig.access.Answer(WithLocalOperator(t.Context()), id, connection.AnswerOnce); err != nil {
		t.Fatalf("once: %v", err)
	}

	reader := &fakeTokenReader{limits: []contracts.Limit{{UsedPercent: 20}}}
	build := BackendRequest{
		Vendor:     backendfixture.Kind,
		Connection: shareTestConnection,
		Person:     "ana",
		Session:    "s1",
		holder:     rig.access,
		Plugins:    []contracts.Plugin{fixturePlugin(reader.read)},
		Limits:     &usage.LimitsCache{Now: time.Now, Timeout: time.Second},
	}
	if _, err := buildBackendFor(t.Context(), clitext.NewMessages(), build); !errors.Is(err, errBackendStarted) {
		t.Fatalf("build err = %v, want the plugin failure after the hold", err)
	}
	if _, err := rig.access.Hold(t.Context(), shareTestConnection, "ana", level); err != nil {
		t.Fatalf("hold after the failed build: %v, want the once grant given back", err)
	}
}
