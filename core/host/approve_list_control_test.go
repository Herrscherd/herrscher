package host

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/internal/connection/relay"
	"github.com/Herrscherd/herrscher/core/internal/organisation"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/approval/approvaldesk"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/connection"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/state/connectionview"
)

const listControlConnection = "conn-ana"

func listControlState(t *testing.T) *state.State {
	t.Helper()
	st := twoPersonState(t)
	live := func() (map[string]bool, error) { return make(map[string]bool), nil }
	if err := st.AddDeclaredConnection(listControlConnection, "testbackend", "ana", false, live); err != nil {
		t.Fatal(err)
	}
	return st
}

type deskAt string

func (d deskAt) SessionOf([]string) string { return string(d) }

func (deskAt) Show(context.Context, *connection.Question) {}

func (deskAt) Close(*connection.Question, connection.Answer) {}

type listControlFixture struct {
	store     *state.State
	approvals *approvaldesk.Desk
	sessions  *sessionTable
	list      *cli.Registry
}

func newListControlFixture(t *testing.T, toolPerson string) listControlFixture {
	t.Helper()
	return newListControlFixtureFor(t, approval.Request{Tool: "shell", Person: toolPerson})
}

func newListControlFixtureFor(t *testing.T, waiting approval.Request) listControlFixture {
	t.Helper()
	store := listControlState(t)
	sessions := newSessionTable(clitext.NewMessages(), nil, nil)
	approvals := testApprovals(t, servedTo(sessions), named("beta"))
	askAndWait(t, approvals, "beta", waiting)
	access := connection.NewAccess(connection.AccessNeeds{
		Messages:  clitext.NewMessages(),
		Directory: connectionTestCatalog(t).over(store),
		Rights:    connectionview.Rights(store),
		Ledger:    store,
		Leases:    &relay.Hub{},
		Desk:      deskAt("beta"),
		Clock:     time.Now,
		NewID:     rand.Text,
	})
	if _, err := access.Hold(t.Context(), listControlConnection, "bob", contracts.LevelRead); !errors.Is(err, connection.ErrAsked) {
		t.Fatalf("hold err = %v, want connection.ErrAsked", err)
	}
	return listControlFixture{
		store:     store,
		approvals: approvals,
		sessions:  sessions,
		list:      approveOver(t, store, approvals, sessions, access),
	}
}

func (f listControlFixture) toolSeenBy(ctx context.Context, t *testing.T) []string {
	t.Helper()
	return f.sessionsWhere(ctx, t, "shell")
}

func (f listControlFixture) seenBy(ctx context.Context, t *testing.T) []string {
	t.Helper()
	return f.sessionsWhere(ctx, t, "")
}

func (f listControlFixture) sessionsWhere(ctx context.Context, t *testing.T, tool string) []string {
	t.Helper()
	rows := listedApprovals(ctx, t, f.list)
	var sessions []string
	for _, row := range rows {
		if tool == "" || row.Tool == tool {
			sessions = append(sessions, row.Session)
		}
	}
	return sessions
}

func holderCtx(principal authz.Principal, holder authz.Holder) context.Context {
	return authz.WithHolder(withPrincipal(principal), holder)
}

func TestApproveListShowsAnOperatorOnlyTheApprovalItCanAllow(t *testing.T) {
	f := newListControlFixture(t, "")
	if seen := f.toolSeenBy(holderCtx(authz.Principal{ID: "ana"}, authz.Human(authz.RoleOperator)), t); !containsSession(seen, "beta") {
		t.Fatalf("operator of ana sees tool approvals %v, want the approval of beta, which approve allow accepts for it", seen)
	}
}

func TestApproveListHidesAnotherPersonsApprovalFromAnOperator(t *testing.T) {
	f := newListControlFixture(t, "bob")
	if seen := f.toolSeenBy(holderCtx(authz.Principal{ID: "ana"}, authz.Human(authz.RoleOperator)), t); containsSession(seen, "beta") {
		t.Fatalf("operator of ana sees tool approvals %v, but approve allow refuses bob's approval to it", seen)
	}
}

func TestApproveListShowsAConnectionManagerTheAccessQuestionOfAnotherSession(t *testing.T) {
	f := newListControlFixture(t, "bob")
	if seen := f.sessionsWhere(holderCtx(authz.Principal{ID: "ana"}, authz.Human(authz.RoleOperator)), t, accessTool); !containsSession(seen, "beta") {
		t.Fatalf("connection manager ana sees access questions %v, want the question of beta", seen)
	}
}

func newOutsiderFixture(t *testing.T) listControlFixture {
	t.Helper()
	f := newListControlFixture(t, "")
	if err := f.store.AddPerson(organisation.Person{ID: "cara", Name: "cara", Identities: []string{"cara"}}); err != nil {
		t.Fatal(err)
	}
	return f
}

func TestApproveListHidesAnAccessQuestionFromAMemberWithoutTheConnection(t *testing.T) {
	f := newOutsiderFixture(t)
	for _, holder := range []authz.Holder{authz.Human(authz.RoleMember), authz.Human(authz.RoleViewer)} {
		ctx := holderCtx(authz.Principal{ID: "cara"}, holder)
		if seen := f.sessionsWhere(ctx, t, accessTool); containsSession(seen, "beta") {
			t.Fatalf("holder %v without a right on conn-ana sees access questions %v, want no question of beta", holder, seen)
		}
	}
}

func TestApproveListHidesAnotherSessionsEntriesFromAMemberAndAViewerWithoutARight(t *testing.T) {
	f := newOutsiderFixture(t)
	for _, holder := range []authz.Holder{authz.Human(authz.RoleMember), authz.Human(authz.RoleViewer)} {
		if seen := f.seenBy(holderCtx(authz.Principal{ID: "cara"}, holder), t); containsSession(seen, "beta") {
			t.Fatalf("holder %v of cara sees %v, want no entry of beta", holder, seen)
		}
	}
}

func TestApproveListShowsAMemberTheAccessQuestionOfHisOwnSession(t *testing.T) {
	f := newListControlFixture(t, "")
	ctx := holderCtx(authz.Principal{ID: "bob"}, authz.Human(authz.RoleMember))
	if seen := f.sessionsWhere(ctx, t, accessTool); !containsSession(seen, "beta") {
		t.Fatalf("member bob, owner of beta, sees access questions %v, want the question of his own session", seen)
	}
}

func TestApproveListShowsAMemberWhoManagesTheConnectionTheAccessQuestion(t *testing.T) {
	f := newListControlFixture(t, "")
	ctx := holderCtx(authz.Principal{ID: "ana"}, authz.Human(authz.RoleMember))
	if seen := f.sessionsWhere(ctx, t, accessTool); !containsSession(seen, "beta") {
		t.Fatalf("member ana, owner of conn-ana, sees access questions %v, want the question of beta that session pick answers for it", seen)
	}
}

func TestApproveListHidesARequiresHumanApprovalFromAnOperator(t *testing.T) {
	f := newRequiresHumanFixture(t)
	if seen := f.sessionsWhere(holderCtx(authz.Principal{ID: "ana"}, authz.Human(authz.RoleOperator)), t, requiresHumanTool); containsSession(seen, "beta") {
		t.Fatalf("operator of ana sees %v, but approve allow refuses a human-only approval to anyone but the owner", seen)
	}
}

func TestApproveListShowsARequiresHumanApprovalToTheOwner(t *testing.T) {
	f := newRequiresHumanFixture(t)
	if seen := f.sessionsWhere(holderCtx(authz.Principal{ID: "ana"}, authz.Human(authz.RoleOwner)), t, requiresHumanTool); !containsSession(seen, "beta") {
		t.Fatalf("owner sees %v, want the human-only approval of beta", seen)
	}
}

const requiresHumanTool = "Bash"

func newRequiresHumanFixture(t *testing.T) listControlFixture {
	t.Helper()
	return newListControlFixtureFor(t, approval.Request{Tool: requiresHumanTool, Subject: "xargs herrscher approve allow"})
}

func TestApproveListHidesAnotherSessionsEntriesFromAnAgentOutsideItsSubtree(t *testing.T) {
	f := newListControlFixture(t, "")
	ctx := holderCtx(authz.SessionPrincipal("alpha"), authz.Agent())
	if seen := f.seenBy(ctx, t); containsSession(seen, "beta") {
		t.Fatalf("agent of alpha sees %v, want no entry of beta", seen)
	}
}

func containsSession(sessions []string, want string) bool {
	for _, session := range sessions {
		if session == want {
			return true
		}
	}
	return false
}

func TestApproveListThroughTheHubShowsAnOwnerEveryPersonsApproval(t *testing.T) {
	st := twoPersonState(t)
	if _, err := st.SetRole("ana", "owner", ""); err != nil {
		t.Fatal(err)
	}
	approvals := testApprovals(t, named("alpha", "beta"))
	for _, session := range []string{"alpha", "beta"} {
		askAndWait(t, approvals, session, approval.Request{Tool: "shell"})
	}
	h := authzHubWithApprovals(t, st, approvals)
	res, err := h.Dispatch(withPrincipal(authz.Principal{ID: "ana"}), []string{"approve", "list", "--json"})
	if err != nil {
		t.Fatalf("approve list through the hub: %v", err)
	}
	raw, err := renderResult(res, true)
	if err != nil {
		t.Fatalf("approve list render: %v", err)
	}
	var rows []listedApprovalRow
	if err := json.Unmarshal([]byte(raw), &rows); err != nil {
		t.Fatalf("approve list %q does not decode: %v", raw, err)
	}
	seen := make([]string, 0, len(rows))
	for _, row := range rows {
		seen = append(seen, row.Session)
	}
	if !containsSession(seen, "alpha") || !containsSession(seen, "beta") {
		t.Fatalf("owner ana sees %v through the hub, want alpha and beta", seen)
	}
}

func TestApproveListHidesASameOwnerSessionOutsideTheAgentsSubtree(t *testing.T) {
	st := twoPersonState(t)
	if err := st.AddSessionInSlot(state.Session{Person: "ana", Name: "gamma", ChannelID: "chan-gamma", Dir: t.TempDir()}, nil); err != nil {
		t.Fatal(err)
	}
	approvals := testApprovals(t, named("alpha"))
	askAndWait(t, approvals, "alpha", approval.Request{Tool: "shell"})
	list := approveOver(t, st, approvals, &sessionTable{}, newAccessRig(t, st).access)

	if seen := listedSessions(holderCtx(authz.SessionPrincipal("gamma"), authz.Agent()), t, list); containsSession(seen, "alpha") {
		t.Fatalf("agent of gamma sees %v, want no entry of alpha, a session of the same person outside its subtree", seen)
	}
}

func TestApproveListHidesAnotherPersonsApprovalsFromAMember(t *testing.T) {
	st := twoPersonState(t)
	approvals := testApprovals(t, named("alpha", "beta"))
	for _, session := range []string{"alpha", "beta"} {
		askAndWait(t, approvals, session, approval.Request{Tool: "shell"})
	}
	list := approveOver(t, st, approvals, &sessionTable{}, newAccessRig(t, st).access)

	if seen := listedSessions(anaAs(authz.Human(authz.RoleMember)), t, list); len(seen) != 1 || seen[0] != "alpha" {
		t.Fatalf("approve list seen by a member of ana = %v, want only alpha, the approval of his own session", seen)
	}
	if seen := listedSessions(anaAs(authz.Human(authz.RoleOperator)), t, list); len(seen) != 2 {
		t.Fatalf("approve list seen by an operator of ana = %v, want alpha and beta, both unbound to a person", seen)
	}
	if owner := listedSessions(anaAs(authz.Human(authz.RoleOwner)), t, list); len(owner) != 2 {
		t.Fatalf("approve list seen by the owner = %v, want alpha and beta", owner)
	}
}
