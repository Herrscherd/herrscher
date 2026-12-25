package connection_test

import (
	"context"
	"errors"
	"strconv"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/connection"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const (
	shown      = "s-owner"
	oneDay     = 24 * time.Hour
	accessWork = backendfixture.Kind + ":work"
)

var errNobody = errors.New("no person stands behind the caller")

type callerKey struct{}

func as(t *testing.T, caller connection.Caller) context.Context {
	t.Helper()
	return context.WithValue(t.Context(), callerKey{}, caller)
}

func asOwner(t *testing.T) context.Context {
	t.Helper()
	return as(t, connection.Caller{Person: authz.LocalPersonID, Owner: true})
}

func asPerson(t *testing.T, person string) context.Context {
	t.Helper()
	return as(t, connection.Caller{Person: person})
}

type callers struct {
	store *state.State
}

func (c callers) Caller(ctx context.Context) (connection.Caller, error) {
	caller, known := ctx.Value(callerKey{}).(connection.Caller)
	if !known {
		return connection.Caller{}, nil
	}
	return caller, nil
}

func (c callers) Author(ctx context.Context) (string, error) {
	caller, err := c.Caller(ctx)
	if err == nil && caller.Person == "" {
		return "", errNobody
	}
	return caller.Person, err
}

func (c callers) Known(person string) bool {
	_, found := c.store.FindPerson(person)
	return found
}

func (c callers) PersonOfSession(session string) string {
	return c.store.PersonOfSession(session)
}

type ended struct {
	connection, person string
}

type leases struct {
	ended []ended
}

func (*leases) RevokeConnection(string) {}

func (l *leases) RevokePerson(connID, person string) int {
	l.ended = append(l.ended, ended{connection: connID, person: person})
	return 1
}

func (*leases) Revoke(string, string) int { return 0 }

type counter struct {
	session   string
	approvers []string
	shown     []*connection.Question
	closed    []connection.Answer
}

func (c *counter) SessionOf(approvers []string) string {
	c.approvers = approvers
	return c.session
}

func (c *counter) Show(_ context.Context, question *connection.Question) {
	c.shown = append(c.shown, question)
}

func (c *counter) Close(_ *connection.Question, answer connection.Answer) {
	c.closed = append(c.closed, answer)
}

type gate struct {
	*connection.Access

	t      *testing.T
	store  *state.State
	now    time.Time
	leases *leases
	desk   *counter
}

func newGate(t *testing.T) *gate {
	t.Helper()
	fx := newFixture(t)
	fx.declare(t, "work")
	g := &gate{t: t, store: fx.store, now: time.Date(2026, 12, 13, 9, 0, 0, 0, time.UTC), leases: &leases{}, desk: &counter{session: shown}}
	asked := 0
	g.Access = connection.NewAccess(connection.AccessNeeds{
		Messages:  clitext.NewMessages(),
		Directory: fx.Directory,
		Rights:    connection.NewRights(fx.store, callers{store: fx.store}),
		Ledger:    fx.store,
		Leases:    g.leases,
		Desk:      g.desk,
		Clock:     g.clock,
		NewID: func() string {
			asked++
			return "q" + strconv.Itoa(asked)
		},
	})
	return g
}

func (g *gate) clock() time.Time {
	return g.now
}

func (g *gate) lend(person string, level contracts.Level) {
	g.t.Helper()
	share := connection.Share{Connection: accessWork, Kind: connection.ShareToPerson, Target: person, Level: level, Origin: connection.ShareOriginCommand, GrantedBy: authz.LocalPersonID}
	if err := g.store.PutShare(share, func() (map[string]bool, error) { return make(map[string]bool), nil }); err != nil {
		g.t.Fatal(err)
	}
}

func (g *gate) hold() (connection.Hold, error) {
	g.t.Helper()
	return g.Hold(g.t.Context(), accessWork, alice, contracts.LevelRead)
}

func (g *gate) mustHold() connection.Hold {
	g.t.Helper()
	hold, err := g.hold()
	if err != nil {
		g.t.Fatalf("hold: %v", err)
	}
	return hold
}

func (g *gate) waiting() []*connection.Question {
	g.t.Helper()
	return g.Pending(asOwner(g.t), func(string) bool { return false })
}

func (g *gate) ask() *connection.Question {
	g.t.Helper()
	if _, err := g.hold(); !errors.Is(err, connection.ErrAsked) {
		g.t.Fatalf("hold err = %v, want ErrAsked", err)
	}
	waiting := g.waiting()
	if len(waiting) != 1 {
		g.t.Fatalf("%d questions wait, want 1", len(waiting))
	}
	return waiting[0]
}

func (g *gate) settle(answer connection.Answer) {
	g.t.Helper()
	if err := g.Answer(asOwner(g.t), g.ask().ID, answer); err != nil {
		g.t.Fatalf("answer %v: %v", answer, err)
	}
}

func TestAPersonWhoHoldsNothingOpensOneQuestion(t *testing.T) {
	g := newGate(t)
	g.ask()
	question := g.ask()
	if question.Person != alice || question.Connection != accessWork || question.Level != contracts.LevelRead || question.Origin != connection.ShareOriginAlways {
		t.Fatalf("question = %+v, want alice on %s at read, origin always", question, accessWork)
	}
	if question.Session != shown || !question.Asked.Equal(g.now) || !question.Expires.Equal(g.now.Add(oneDay)) {
		t.Fatalf("question = %+v, want it shown in %s for a day from now", question, shown)
	}
	if len(g.desk.shown) != 1 || len(g.desk.approvers) != 1 || g.desk.approvers[0] != authz.LocalPersonID {
		t.Fatalf("shown %d times to %v, want once to the owner", len(g.desk.shown), g.desk.approvers)
	}
}

func TestAQuestionAtAnotherLevelIsAnotherQuestion(t *testing.T) {
	g := newGate(t)
	g.ask()
	if _, err := g.Hold(t.Context(), accessWork, alice, contracts.LevelWrite); !errors.Is(err, connection.ErrAsked) {
		t.Fatalf("hold err = %v, want ErrAsked", err)
	}
	if waiting := g.waiting(); len(waiting) != 2 {
		t.Fatalf("%d questions wait, want one per level", len(waiting))
	}
}

func TestAQuestionStopsWaitingAfterADay(t *testing.T) {
	g := newGate(t)
	questionID := g.ask().ID
	g.now = g.now.Add(oneDay)
	if g.Asked(questionID) || len(g.waiting()) != 0 {
		t.Fatal("the question still waits after a day")
	}
	if err := g.Answer(asOwner(t), questionID, connection.AnswerAlways); !errors.Is(err, connection.ErrNoQuestion) {
		t.Fatalf("answer err = %v, want ErrNoQuestion", err)
	}
}

func TestOnlyAManagerOfTheConnectionAnswers(t *testing.T) {
	tests := []struct {
		name   string
		caller connection.Caller
		want   error
	}{
		{name: "the owner of the daemon", caller: connection.Caller{Person: authz.LocalPersonID, Owner: true}},
		{name: "a holder of the manage right", caller: connection.Caller{Person: bob}},
		{name: "the person who asked", caller: connection.Caller{Person: alice}, want: connection.ErrNotApprover},
		{name: "nobody known", want: connection.ErrNotApprover},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			g := newGate(t)
			g.lend(bob, contracts.LevelAdmin)
			questionID := g.ask().ID
			if err := g.Answer(as(t, tt.caller), questionID, connection.AnswerAlways); !errors.Is(err, tt.want) {
				t.Fatalf("answer err = %v, want %v", err, tt.want)
			}
			refused := tt.want != nil
			if g.Asked(questionID) != refused {
				t.Fatalf("the question waits = %v, want %v", !refused, refused)
			}
			if _, shared := g.store.ShareOf(accessWork, alice); shared == refused {
				t.Fatalf("shared = %v, want %v", shared, !refused)
			}
		})
	}
}

func TestAQuestionIsAnsweredOnlyOnce(t *testing.T) {
	g := newGate(t)
	questionID := g.ask().ID
	if err := g.Answer(asOwner(t), questionID, connection.AnswerDeny); err != nil {
		t.Fatalf("first answer: %v", err)
	}
	if err := g.Answer(asOwner(t), questionID, connection.AnswerAlways); !errors.Is(err, connection.ErrNoQuestion) {
		t.Fatalf("second answer err = %v, want ErrNoQuestion", err)
	}
	if _, shared := g.store.ShareOf(accessWork, alice); shared || len(g.desk.closed) != 1 {
		t.Fatalf("shared = %v, closed %v, want the first answer alone", shared, g.desk.closed)
	}
}

func TestADenialEndsTheLeasesAndStopsTheQuestionForADay(t *testing.T) {
	g := newGate(t)
	g.settle(connection.AnswerDeny)
	if len(g.leases.ended) != 1 || g.leases.ended[0] != (ended{connection: accessWork, person: alice}) {
		t.Fatalf("ended = %+v, want those of alice on %s", g.leases.ended, accessWork)
	}
	if _, err := g.hold(); !errors.Is(err, connection.ErrDenied) || len(g.waiting()) != 0 {
		t.Fatalf("hold err = %v, want ErrDenied and no question", err)
	}
	g.now = g.now.Add(oneDay)
	g.ask()
}

func TestAOnceAnswerIsSpentByTheFirstHold(t *testing.T) {
	g := newGate(t)
	g.settle(connection.AnswerOnce)
	if hold := g.mustHold(); hold.Level != contracts.LevelRead || !hold.Still() {
		t.Fatalf("hold = %+v, want a use at read", hold)
	}
	g.ask()
}

func TestAOnceAnswerExpiresAfterAnHour(t *testing.T) {
	g := newGate(t)
	g.settle(connection.AnswerOnce)
	g.now = g.now.Add(time.Hour)
	g.ask()
}

func TestARefundedHoldCanBeTakenAgain(t *testing.T) {
	g := newGate(t)
	g.settle(connection.AnswerOnce)
	if err := g.mustHold().Refund(); err != nil {
		t.Fatalf("refund: %v", err)
	}
	g.mustHold()
}

func TestAPersonRefusedMeanwhileLosesTheirHoldAndItsRefund(t *testing.T) {
	g := newGate(t)
	g.settle(connection.AnswerOnce)
	hold := g.mustHold()
	denial := connection.Grant{Connection: accessWork, Person: alice, Kind: connection.GrantDenied, Expires: g.now.Add(time.Hour)}
	if err := g.store.PutAccessGrant(denial, g.now); err != nil {
		t.Fatal(err)
	}
	if hold.Still() {
		t.Fatal("the hold outlives the refusal")
	}
	if err := hold.Refund(); err != nil {
		t.Fatalf("refund: %v", err)
	}
	if _, err := g.hold(); !errors.Is(err, connection.ErrDenied) {
		t.Fatalf("hold err = %v, want ErrDenied", err)
	}
}

func TestAnAlwaysAnswerSharesTheConnection(t *testing.T) {
	g := newGate(t)
	g.settle(connection.AnswerAlways)
	share, shared := g.store.ShareOf(accessWork, alice)
	if !shared {
		t.Fatal("no share after always")
	}
	if share.Level != contracts.LevelRead || share.Origin != connection.ShareOriginAlways || share.GrantedBy != authz.LocalPersonID || !share.CreatedAt.Equal(g.now) {
		t.Fatalf("share = %+v, want read, always, from the owner, now", share)
	}
	g.mustHold()
}

func TestARequestAsksForAShareGivenInChat(t *testing.T) {
	g := newGate(t)
	request, err := g.Request(asPerson(t, alice), accessWork, contracts.LevelWrite)
	if err != nil || request.Held || request.Person != alice {
		t.Fatalf("request = %+v, %v, want the question of alice", request, err)
	}
	waiting := g.waiting()
	if len(waiting) != 1 || waiting[0].Origin != connection.ShareOriginChat || waiting[0].Level != contracts.LevelWrite {
		t.Fatalf("waiting = %+v, want one question at write from the chat", waiting)
	}
	g.lend(bob, contracts.LevelRead)
	if request, err = g.Request(asPerson(t, bob), accessWork, contracts.LevelRead); err != nil || !request.Held {
		t.Fatalf("request = %+v, %v, want what bob already holds", request, err)
	}
}

func TestARequestIsRefusedWithoutAQuestion(t *testing.T) {
	g := newGate(t)
	tests := []struct {
		name   string
		connID string
		caller connection.Caller
		want   error
	}{
		{name: "an unknown connection", connID: backendfixture.Kind + ":ghost", caller: connection.Caller{Person: alice}, want: connection.ErrUnknown},
		{name: "nobody behind the caller", connID: accessWork, want: errNobody},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := g.Request(as(t, tt.caller), tt.connID, contracts.LevelRead); !errors.Is(err, tt.want) {
				t.Fatalf("request err = %v, want %v", err, tt.want)
			}
			if len(g.waiting()) != 0 {
				t.Fatal("the refused request opened a question")
			}
		})
	}
}

func TestAnOutsiderOfTheOrgIsNeitherGivenNorAskedFor(t *testing.T) {
	g := newGate(t)
	if err := g.store.CreateOrg(orgName, bob); err != nil {
		t.Fatal(err)
	}
	if err := g.store.MoveConnectionToOrg(accessWork, orgName); err != nil {
		t.Fatal(err)
	}
	if _, err := g.hold(); !errors.Is(err, connection.ErrNotShared) {
		t.Fatalf("hold err = %v, want ErrNotShared", err)
	}
	if _, err := g.Request(asPerson(t, alice), accessWork, contracts.LevelRead); !errors.Is(err, connection.ErrNotMember) {
		t.Fatalf("request err = %v, want ErrNotMember", err)
	}
	if len(g.waiting()) != 0 {
		t.Fatal("an outsider opened a question")
	}
}

func TestPendingListsWhatTheCallerFollowsOrManages(t *testing.T) {
	tests := []struct {
		name    string
		caller  connection.Caller
		follows bool
		want    int
	}{
		{name: "a manager", caller: connection.Caller{Person: authz.LocalPersonID, Owner: true}, want: 1},
		{name: "the session of a manager", caller: connection.Caller{Person: authz.LocalPersonID, Session: "s1", Owner: true}},
		{name: "a person who follows the session", caller: connection.Caller{Person: bob}, follows: true, want: 1},
		{name: "another person", caller: connection.Caller{Person: bob}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			g := newGate(t)
			g.ask()
			if got := g.Pending(as(t, tt.caller), func(session string) bool { return tt.follows && session == shown }); len(got) != tt.want {
				t.Fatalf("%d questions listed, want %d", len(got), tt.want)
			}
		})
	}
}

func TestEveryAnswerIsNamedByItsWord(t *testing.T) {
	for _, answer := range connection.Answers() {
		if named, known := connection.AnswerNamed(answer.String()); !known || named != answer {
			t.Errorf("AnswerNamed(%q) = %v, %v", answer, named, known)
		}
	}
	if _, known := connection.AnswerNamed("maybe"); known {
		t.Error("an unknown word names an answer")
	}
}
