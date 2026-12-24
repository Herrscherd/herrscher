package host

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/connection"
	"github.com/Herrscherd/herrscher/core/internal/state"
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
	approvals *approvalTable
	sessions  *sessionTable
	tree      approval.Tree
	list      func(context.Context, contracts.Input) (contracts.Result, error)
}

func newListControlFixture(t *testing.T, toolPerson string) listControlFixture {
	t.Helper()
	store := listControlState(t)
	sessions := newSessionTable(clitext.NewMessages(), nil, nil)
	now := time.Now()
	approvals := newApprovalTableWithNoMountedLeaf(io.Discard)
	approvals.m["beta"] = &pendingApproval{id: "beta", session: "beta", req: approval.Request{Tool: "shell", Person: toolPerson}, asked: now, deadline: now.Add(time.Hour)}
	access := connection.NewAccess(connection.AccessNeeds{
		Messages:  clitext.NewMessages(),
		Directory: connectionTestCatalog(t).over(store),
		Rights:    connectionRights(store),
		Ledger:    store,
		Leases:    &relayHub{},
		Desk:      deskAt("beta"),
		Clock:     time.Now,
		NewID:     newApprovalID,
	})
	if _, err := access.Hold(t.Context(), listControlConnection, "bob", contracts.LevelRead); !errors.Is(err, connection.ErrAsked) {
		t.Fatalf("hold err = %v, want connection.ErrAsked", err)
	}
	tree := cli.NewRegistry(clitext.NewMessages()).Index()
	return listControlFixture{
		store:     store,
		approvals: approvals,
		sessions:  sessions,
		tree:      tree,
		list:      approveListRun(store, approvals, sessions, access, tree),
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
	res, err := f.list(ctx, contracts.Input{JSON: true})
	if err != nil {
		t.Fatalf("approve list: %v", err)
	}
	raw, err := renderResult(res, true)
	if err != nil {
		t.Fatalf("approve list render: %v", err)
	}
	var rows []PendingApproval
	if err := json.Unmarshal([]byte(raw), &rows); err != nil {
		t.Fatalf("approve list %q does not decode: %v", raw, err)
	}
	var sessions []string
	for _, row := range rows {
		if tool == "" || row.Tool == tool {
			sessions = append(sessions, row.Session)
		}
	}
	return sessions
}

func holderCtx(principal authz.Principal, holder authz.Holder) context.Context {
	return withCallerHolder(withPrincipal(principal), holder)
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
	if err := f.store.AddPerson(state.Person{ID: "cara", Name: "cara", Identities: []string{"cara"}}); err != nil {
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
	f := newListControlFixture(t, "")
	now := time.Now()
	f.approvals.m["beta"] = &pendingApproval{id: "beta", session: "beta", req: approval.Request{Tool: requiresHumanTool, Subject: "xargs herrscher approve allow"}, asked: now, deadline: now.Add(time.Hour)}
	return f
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
	now := time.Now()
	approvals := newApprovalTableWithNoMountedLeaf(io.Discard)
	for _, session := range []string{"alpha", "beta"} {
		approvals.m[session] = &pendingApproval{id: session, session: session, req: approval.Request{Tool: "shell"}, asked: now, deadline: now.Add(time.Hour)}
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
	var rows []PendingApproval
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
	now := time.Now()
	approvals := newApprovalTableWithNoMountedLeaf(io.Discard)
	approvals.m["alpha"] = &pendingApproval{id: "alpha", session: "alpha", req: approval.Request{Tool: "shell"}, asked: now, deadline: now.Add(time.Hour)}
	list := approveListRun(st, approvals, &sessionTable{}, newAccessRig(t, st).access, cli.NewRegistry(clitext.NewMessages()).Index())

	if seen := listedApprovalSessions(holderCtx(authz.SessionPrincipal("gamma"), authz.Agent()), t, list); containsSession(seen, "alpha") {
		t.Fatalf("agent of gamma sees %v, want no entry of alpha, a session of the same person outside its subtree", seen)
	}
}
