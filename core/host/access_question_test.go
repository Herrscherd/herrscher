package host

import (
	"context"
	"errors"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/connection"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func accessTestSessions(clock *time.Time) *sessionTable {
	sessions := newSessionTable(clitext.NewMessages(), fixedLanguageSource(i18n.English), nil)
	sessions.access.clock = func() time.Time { return *clock }
	sessions.liveness = func() (map[string]bool, error) { return make(map[string]bool), nil }
	return sessions
}

func accessTestRequest(store *state.State, sessions *sessionTable) BackendRequest {
	return BackendRequest{
		Connection: shareTestConnection,
		Person:     "ana",
		Session:    "s1",
		Shares:     newShareLedger(store).withSessions(sessions),
	}
}

func accessTestPending(t *testing.T, sessions *sessionTable) *accessQuestion {
	t.Helper()
	questions := sessions.access.pending()
	if len(questions) != 1 {
		t.Fatalf("pending questions = %d, want 1", len(questions))
	}
	return questions[0]
}

func TestAnAccessAnswerIsParsedOnlyWithItsPrefixAndAKnownScope(t *testing.T) {
	id, scope, ok := parseAccessPick(accessPickPrefix + "req1:always")
	if !ok || id != "req1" || scope != accessAlways {
		t.Fatalf("parse = (%q, %v, %v), want (req1, always, true)", id, scope, ok)
	}
	for _, value := range []string{"req1:always", accessPickPrefix + "req1", accessPickPrefix + "req1:maybe"} {
		if _, _, ok := parseAccessPick(value); ok {
			t.Fatalf("parseAccessPick(%q) accepted", value)
		}
	}
}

func TestAnAccessLeaseIsRefusedAtOnceAndOpensTheQuestion(t *testing.T) {
	store := shareTestStore(t, shareTestConnection)
	clock := time.Date(2026, 12, 13, 9, 0, 0, 0, time.UTC)
	sessions := accessTestSessions(&clock)
	req := accessTestRequest(store, sessions)

	started := time.Now()
	_, err := accessLease(context.Background(), req, accessLevel)
	if !errors.Is(err, errAccessAsked) {
		t.Fatalf("lease err = %v, want errAccessAsked", err)
	}
	if elapsed := time.Since(started); elapsed > time.Second {
		t.Fatalf("lease took %v, it must not wait for the owner", elapsed)
	}
	question := accessTestPending(t, sessions)
	if question.person != "ana" || question.connection != shareTestConnection || question.level != accessLevel || question.origin != connection.ShareOriginAlways {
		t.Fatalf("question = %+v, want ana on the connection at read, origin always", question)
	}
}

func TestAPendingQuestionIsNotOpenedTwice(t *testing.T) {
	store := shareTestStore(t, shareTestConnection)
	clock := time.Date(2026, 12, 13, 9, 0, 0, 0, time.UTC)
	sessions := accessTestSessions(&clock)
	req := accessTestRequest(store, sessions)

	for range 2 {
		if _, err := accessLease(context.Background(), req, accessLevel); !errors.Is(err, errAccessAsked) {
			t.Fatalf("lease err = %v, want errAccessAsked", err)
		}
	}
	accessTestPending(t, sessions)
}

func TestOnlyTheOwnerAnswersAnAccessQuestion(t *testing.T) {
	store := shareTestStore(t, shareTestConnection)
	clock := time.Date(2026, 12, 13, 9, 0, 0, 0, time.UTC)
	sessions := accessTestSessions(&clock)
	req := accessTestRequest(store, sessions)
	if _, err := accessLease(context.Background(), req, accessLevel); !errors.Is(err, errAccessAsked) {
		t.Fatalf("lease err = %v, want errAccessAsked", err)
	}
	id := accessTestPending(t, sessions).id

	if err := answerAccessPick(context.Background(), store, sessions, accessPickPrefix+id+":always"); !errors.Is(err, errAccessNotOwner) {
		t.Fatalf("stranger answer err = %v, want errAccessNotOwner", err)
	}
	if pending := sessions.access.has(id); !pending {
		t.Fatal("a refused answer closed the question")
	}
	if _, found := store.ShareOf(shareTestConnection, "ana"); found {
		t.Fatal("a refused answer created a share")
	}

	if err := answerAccessPick(WithLocalOperator(context.Background()), store, sessions, accessPickPrefix+id+":deny"); err != nil {
		t.Fatalf("owner answer: %v", err)
	}
	if pending := sessions.access.has(id); pending {
		t.Fatal("the owner's answer left the question open")
	}
}

func TestAnAnswerToAnExpiredQuestionIsRefused(t *testing.T) {
	store := shareTestStore(t, shareTestConnection)
	clock := time.Date(2026, 12, 13, 9, 0, 0, 0, time.UTC)
	sessions := accessTestSessions(&clock)
	err := answerAccessPick(WithLocalOperator(context.Background()), store, sessions, accessPickPrefix+"gone:once")
	if !errors.Is(err, errNoPendingChoice) {
		t.Fatalf("err = %v, want errNoPendingChoice", err)
	}
}

func TestADenialStopsTheQuestionUntilItExpires(t *testing.T) {
	store := shareTestStore(t, shareTestConnection)
	clock := time.Date(2026, 12, 13, 9, 0, 0, 0, time.UTC)
	sessions := accessTestSessions(&clock)
	req := accessTestRequest(store, sessions)
	if _, err := accessLease(context.Background(), req, accessLevel); !errors.Is(err, errAccessAsked) {
		t.Fatalf("lease err = %v, want errAccessAsked", err)
	}
	id := accessTestPending(t, sessions).id
	if err := answerAccessQuestion(WithLocalOperator(context.Background()), store, sessions, id, accessDeny); err != nil {
		t.Fatalf("deny: %v", err)
	}

	if _, err := accessLease(context.Background(), req, accessLevel); !errors.Is(err, errAccessDenied) {
		t.Fatalf("lease after deny err = %v, want errAccessDenied", err)
	}
	if n := len(sessions.access.pending()); n != 0 {
		t.Fatalf("a denied person was asked again: %d pending", n)
	}

	clock = clock.Add(accessDenyTTL)
	if _, err := accessLease(context.Background(), req, accessLevel); !errors.Is(err, errAccessAsked) {
		t.Fatalf("lease after the denial expired err = %v, want errAccessAsked", err)
	}
}

func TestAOnceAnswerIsSpentByTheFirstLease(t *testing.T) {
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

	lease, err := accessLease(context.Background(), req, accessLevel)
	if err != nil {
		t.Fatalf("first lease after once: %v", err)
	}
	if lease.Connection != shareTestConnection || lease.Level != accessLevel {
		t.Fatalf("lease = %+v, want the connection at read", lease)
	}
	if _, err := accessLease(context.Background(), req, accessLevel); !errors.Is(err, errAccessAsked) {
		t.Fatalf("second lease err = %v, want the once grant spent and the question asked again", err)
	}
}

func TestAOnceAnswerExpiresAfterItsTTL(t *testing.T) {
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
	clock = clock.Add(accessOnceTTL)
	if _, err := accessLease(context.Background(), req, accessLevel); !errors.Is(err, errAccessAsked) {
		t.Fatalf("lease after the once TTL err = %v, want errAccessAsked", err)
	}
}

func TestAnAlwaysAnswerCreatesAReadShareWithItsOrigin(t *testing.T) {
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
		t.Fatal("no share after always")
	}
	if share.Level != accessLevel || share.Origin != connection.ShareOriginAlways || share.GrantedBy != state.LocalPersonID {
		t.Fatalf("share = level %q origin %q granted by %q, want read, always, the owner", share.Level, share.Origin, share.GrantedBy)
	}
}

func TestApproveAllowAlwaysFromTheOwnerCreatesTheShare(t *testing.T) {
	store := shareTestStore(t, shareTestConnection)
	clock := time.Date(2026, 12, 13, 9, 0, 0, 0, time.UTC)
	sessions := accessTestSessions(&clock)
	req := accessTestRequest(store, sessions)
	if _, err := accessLease(context.Background(), req, accessLevel); !errors.Is(err, errAccessAsked) {
		t.Fatalf("lease err = %v, want errAccessAsked", err)
	}
	id := accessTestPending(t, sessions).id
	if err := answerAccessFromApprove(WithLocalOperator(context.Background()), store, sessions, id, scopeAlways); err != nil {
		t.Fatalf("approve allow --always: %v", err)
	}
	if _, found := store.ShareOf(shareTestConnection, "ana"); !found {
		t.Fatal("approve allow --always created no share")
	}
}

func TestAnAccessAnswerIsNotAHubPick(t *testing.T) {
	h := &hub{}
	if h.Pick("s1", accessPickPrefix+"req1:once") {
		t.Fatal("hub.Pick took an access answer")
	}
}

func TestConnectionRequestRefusesAnUnknownConnection(t *testing.T) {
	store := connectionTestState(t)
	catalog := connectionTestCatalog(t, "")
	clock := time.Date(2026, 12, 13, 9, 0, 0, 0, time.UTC)
	sessions := accessTestSessions(&clock)
	input := contracts.Input{Rest: []string{"testbackend:ghost"}}
	_, err := requestConnection(WithLocalOperator(context.Background()), clitext.NewMessages(), i18n.English, store, catalog.over(store), sessions, input)
	if !errors.Is(err, connection.ErrUnknown) {
		t.Fatalf("err = %v, want connection.ErrUnknown", err)
	}
	if n := len(sessions.access.pending()); n != 0 {
		t.Fatalf("an unknown connection opened %d questions", n)
	}
}

func TestConnectionRequestRefusesAnUnofferedLevel(t *testing.T) {
	input := contracts.Input{Args: map[string]string{connAccessParam: "root"}}
	_, err := requestLevelOf(clitext.NewMessages(), input)
	if !errors.Is(err, errConnectionRequestLevel) {
		t.Fatalf("err = %v, want errConnectionRequestLevel", err)
	}
}
