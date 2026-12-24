package host

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/connection"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/usage"
)

func addManagerOfConnection(t *testing.T, store *state.State, person string) {
	t.Helper()
	if err := store.AddPerson(state.Person{ID: person, Name: person, Identities: []string{person}}); err != nil {
		t.Fatal(err)
	}
	live := func() (map[string]bool, error) { return make(map[string]bool), nil }
	share := connection.Share{Connection: shareTestConnection, Kind: connection.ShareToPerson, Target: person, Level: contracts.LevelAdmin, Origin: connection.ShareOriginCommand, GrantedBy: state.LocalPersonID}
	if err := store.PutShare(share, live); err != nil {
		t.Fatal(err)
	}
}

func TestAHolderOfTheManageRightWhoIsNeitherOwnerNorOperatorAnswers(t *testing.T) {
	store := shareTestStore(t, shareTestConnection)
	addManagerOfConnection(t, store, "bea")
	clock := time.Date(2026, 12, 13, 9, 0, 0, 0, time.UTC)
	sessions := accessTestSessions(&clock)
	req := accessTestRequest(store, sessions)
	if _, err := accessLease(context.Background(), req, accessLevel); !errors.Is(err, errAccessAsked) {
		t.Fatalf("lease err = %v, want errAccessAsked", err)
	}
	id := accessTestPending(t, sessions).id

	if err := answerAccessQuestion(principalCtx(t, "bea"), store, sessions, id, accessDeny); err != nil {
		t.Fatalf("holder of the Gérer right answer: %v", err)
	}
	if len(sessions.access.pending()) != 0 {
		t.Fatal("the holder's answer left the question open")
	}
}

func TestAMemberWithoutTheManageRightIsRefusedAndTheQuestionStaysOpen(t *testing.T) {
	store := shareTestStore(t, shareTestConnection)
	clock := time.Date(2026, 12, 13, 9, 0, 0, 0, time.UTC)
	sessions := accessTestSessions(&clock)
	req := accessTestRequest(store, sessions)
	if _, err := accessLease(context.Background(), req, accessLevel); !errors.Is(err, errAccessAsked) {
		t.Fatalf("lease err = %v, want errAccessAsked", err)
	}
	id := accessTestPending(t, sessions).id

	if err := answerAccessQuestion(principalCtx(t, "ana"), store, sessions, id, accessAlways); !errors.Is(err, errAccessNotOwner) {
		t.Fatalf("member answer err = %v, want errAccessNotOwner", err)
	}
	if pending := sessions.access.has(id); !pending {
		t.Fatal("a refused member answer consumed the question")
	}
	if _, found := store.ShareOf(shareTestConnection, "ana"); found {
		t.Fatal("a refused member answer created a share")
	}
}

func TestAnAccessQuestionIsAnsweredOnlyOnce(t *testing.T) {
	store := shareTestStore(t, shareTestConnection)
	clock := time.Date(2026, 12, 13, 9, 0, 0, 0, time.UTC)
	sessions := accessTestSessions(&clock)
	req := accessTestRequest(store, sessions)
	if _, err := accessLease(context.Background(), req, accessLevel); !errors.Is(err, errAccessAsked) {
		t.Fatalf("lease err = %v, want errAccessAsked", err)
	}
	id := accessTestPending(t, sessions).id
	owner := WithLocalOperator(context.Background())

	if err := answerAccessQuestion(owner, store, sessions, id, accessDeny); err != nil {
		t.Fatalf("first answer: %v", err)
	}
	if err := answerAccessQuestion(owner, store, sessions, id, accessAlways); !errors.Is(err, errNoPendingChoice) {
		t.Fatalf("second answer err = %v, want errNoPendingChoice", err)
	}
	if _, found := store.ShareOf(shareTestConnection, "ana"); found {
		t.Fatal("the second answer created a share")
	}
}

func TestAFailedBackendBuildGivesTheOnceGrantBack(t *testing.T) {
	store := shareTestStore(t, shareTestConnection)
	clock := time.Date(2026, 12, 13, 9, 0, 0, 0, time.UTC)
	sessions := accessTestSessions(&clock)
	req := accessTestRequest(store, sessions)
	if _, err := accessLease(context.Background(), req, accessLevel); !errors.Is(err, errAccessAsked) {
		t.Fatalf("lease err = %v, want errAccessAsked", err)
	}
	id := accessTestPending(t, sessions).id
	if err := answerAccessQuestion(WithLocalOperator(context.Background()), store, sessions, id, accessOnce); err != nil {
		t.Fatalf("once: %v", err)
	}

	memoized := req
	memoized.leases = &leaseMemo{}
	if _, err := memoized.connectionLease(context.Background(), accessLevel); err != nil {
		t.Fatalf("lease spending the once grant: %v", err)
	}
	if err := memoized.refundOnceGrant(); err != nil {
		t.Fatalf("refund: %v", err)
	}
	if err := memoized.refundOnceGrant(); err != nil {
		t.Fatalf("second refund: %v", err)
	}
	if _, err := accessLease(context.Background(), req, accessLevel); err != nil {
		t.Fatalf("lease after refund: %v", err)
	}
}

func TestARefusedPersonGetsNoOnceGrantBack(t *testing.T) {
	store := shareTestStore(t, shareTestConnection)
	clock := time.Date(2026, 12, 13, 9, 0, 0, 0, time.UTC)
	sessions := accessTestSessions(&clock)
	req := accessTestRequest(store, sessions)
	if _, err := accessLease(context.Background(), req, accessLevel); !errors.Is(err, errAccessAsked) {
		t.Fatalf("lease err = %v, want errAccessAsked", err)
	}
	id := accessTestPending(t, sessions).id
	if err := answerAccessQuestion(WithLocalOperator(context.Background()), store, sessions, id, accessOnce); err != nil {
		t.Fatalf("once: %v", err)
	}

	memoized := req
	memoized.leases = &leaseMemo{}
	if _, err := memoized.connectionLease(context.Background(), accessLevel); err != nil {
		t.Fatalf("lease spending the once grant: %v", err)
	}
	denial := connection.Grant{Connection: shareTestConnection, Person: req.Person, Kind: connection.GrantDenied, Expires: clock.Add(time.Hour)}
	if err := store.PutAccessGrant(denial, clock); err != nil {
		t.Fatalf("deny: %v", err)
	}
	if err := memoized.refundOnceGrant(); err != nil {
		t.Fatalf("refund: %v", err)
	}
	_, spent, err := store.TakeOnceGrant(shareTestConnection, req.Person, accessLevel, clock)
	if err != nil {
		t.Fatalf("take: %v", err)
	}
	if spent {
		t.Fatal("a refused person got the once grant back")
	}
}

func TestAnAlwaysAnswerStampsTheShareWithTheInjectedClock(t *testing.T) {
	store := shareTestStore(t, shareTestConnection)
	clock := time.Date(2026, 12, 13, 9, 0, 0, 0, time.UTC)
	sessions := accessTestSessions(&clock)
	req := accessTestRequest(store, sessions)
	if _, err := accessLease(context.Background(), req, accessLevel); !errors.Is(err, errAccessAsked) {
		t.Fatalf("lease err = %v, want errAccessAsked", err)
	}
	id := accessTestPending(t, sessions).id
	if err := answerAccessQuestion(WithLocalOperator(context.Background()), store, sessions, id, accessAlways); err != nil {
		t.Fatalf("always: %v", err)
	}
	share, found := store.ShareOf(shareTestConnection, "ana")
	if !found {
		t.Fatal("always created no share")
	}
	if !share.CreatedAt.Equal(clock) {
		t.Fatalf("share created at %v, want the injected clock %v", share.CreatedAt, clock)
	}
}

func TestNoConnectionTokenReachesAnAccessQuestion(t *testing.T) {
	fx := isolateTokenTest(t)
	if _, err := addWithToken(t, fx, "testbackend:work", tokenSentinel+"\n"); err != nil {
		t.Fatal(err)
	}
	clock := time.Date(2026, 12, 13, 9, 0, 0, 0, time.UTC)
	sessions := accessTestSessions(&clock)
	req := BackendRequest{Connection: "testbackend:work", Person: "ana", Session: "s1", Shares: newShareLedger(fx.store).withSessions(sessions)}
	if _, err := accessLease(WithLocalOperator(context.Background()), req, accessLevel); !errors.Is(err, errAccessAsked) {
		t.Fatalf("lease err = %v, want errAccessAsked", err)
	}
	question := accessTestPending(t, sessions)
	requireNoToken(t, "the question", strings.Join([]string{question.id, question.connection, question.person, question.session, question.origin, question.owner}, " "))

	for _, entry := range accessPendingEntries(WithLocalOperator(context.Background()), fx.store, sessions, clock) {
		requireNoToken(t, "the approve list", entry.ID+" "+entry.Session+" "+entry.Subject)
	}

	if err := fx.store.AddPerson(state.Person{ID: "ana", Identities: []string{"ana"}}); err != nil {
		t.Fatal(err)
	}
	input := contracts.Input{Rest: []string{"testbackend:work"}}
	reply, err := requestConnection(principalCtx(t, "ana"), clitext.NewMessages(), i18n.English, fx.store, fx.catalog.over(fx.store), sessions, input)
	if err != nil {
		t.Fatalf("connection request: %v", err)
	}
	requireNoToken(t, "the connection request output", reply)
}

func requireNoToken(t *testing.T, where, text string) {
	t.Helper()
	if strings.Contains(text, tokenSentinel) {
		t.Fatalf("%s carries the connection token", where)
	}
}

func TestBuildBackendGivesTheOnceGrantBackWhenTheBackendFailsToStart(t *testing.T) {
	fx := isolateTokenTest(t)
	if err := fx.tokens.Store(t.Context(), shareTestConnection, tokenSentinel); err != nil {
		t.Fatal(err)
	}
	store := shareTestStore(t, shareTestConnection)
	clock := time.Date(2026, 12, 13, 9, 0, 0, 0, time.UTC)
	sessions := accessTestSessions(&clock)
	req := accessTestRequest(store, sessions)
	req.Vendor = backendfixture.Kind
	level := tokenLeaseLevel(req, backendfixture.Kind)
	if _, err := accessLease(context.Background(), req, level); !errors.Is(err, errAccessAsked) {
		t.Fatalf("lease err = %v, want errAccessAsked", err)
	}
	id := accessTestPending(t, sessions).id
	if err := answerAccessQuestion(WithLocalOperator(context.Background()), store, sessions, id, accessOnce); err != nil {
		t.Fatalf("once: %v", err)
	}

	reader := &fakeTokenReader{limits: []contracts.Limit{{UsedPercent: 20}}}
	build := req
	build.Plugins = []contracts.Plugin{fixturePlugin(reader.read)}
	build.Limits = &usage.LimitsCache{Now: time.Now, Timeout: time.Second}
	if _, _, err := buildBackend(t.Context(), clitext.NewMessages(), build); !errors.Is(err, errBackendStarted) {
		t.Fatalf("build err = %v, want the plugin failure after the lease", err)
	}
	if _, err := accessLease(context.Background(), req, level); err != nil {
		t.Fatalf("lease after the failed build: %v, want the once grant given back", err)
	}
}
