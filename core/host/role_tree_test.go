package host

import (
	"context"
	"errors"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/access/accesscmd"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

type roleLeafCall struct {
	path   []string
	args   []string
	writes bool
}

func roleOwnerLeaves() []roleLeafCall {
	return []roleLeafCall{
		{path: []string{accesscmd.FamilyName, "list"}, args: []string{accesscmd.FamilyName, "list"}},
		{path: []string{accesscmd.FamilyName, "grant"}, args: []string{accesscmd.FamilyName, "grant", "chat:9", "viewer"}, writes: true},
		{path: []string{accesscmd.FamilyName, "revoke"}, args: []string{accesscmd.FamilyName, "revoke", "chat:9"}, writes: true},
		{path: []string{accesscmd.FamilyName, "show"}, args: []string{accesscmd.FamilyName, "show", "chat:9"}},
	}
}

func roleMapLeaves() []roleLeafCall {
	return []roleLeafCall{
		{path: []string{accesscmd.FamilyName, "map", "add"}, args: []string{accesscmd.FamilyName, "map", "add", "staff", "member"}, writes: true},
		{path: []string{accesscmd.FamilyName, "map", "remove"}, args: []string{accesscmd.FamilyName, "map", "remove", "staff"}, writes: true},
		{path: []string{accesscmd.FamilyName, "map", "list"}, args: []string{accesscmd.FamilyName, "map", "list"}},
	}
}

func roleLeaves() []roleLeafCall {
	return append(roleOwnerLeaves(), roleMapLeaves()...)
}

func withRoleFamily(t *testing.T, h *hub) *hub {
	t.Helper()
	needs := roleNeeds(h.reg, clitext.NewMessages(), Options{live: newOperatorLanguage(i18n.English)}, h.st)
	if err := accesscmd.Mount(h.reg, needs); err != nil {
		t.Fatalf("mount the role commands: %v", err)
	}
	return h
}

func roleHub(t *testing.T) *hub {
	t.Helper()
	st := authzState(t, nil, map[string]string{"chat:1": "owner", "chat:2": "operator", "chat:3": "member", "chat:4": "viewer"})
	return authzHubOver(t, st, productionRegistry(t))
}

func TestOnlyTheOwnerRunsTheRoleLeavesOutsideTheMapGroup(t *testing.T) {
	h := roleHub(t)
	for _, leaf := range roleOwnerLeaves() {
		checkLeafRoles(t, h, leaf.args, []string{"chat:1"}, []string{"chat:2", "chat:3", "chat:4"})
	}
}

func TestAnOperatorRunsTheRoleMapLeavesWhileAMemberAndAViewerRunNone(t *testing.T) {
	h := roleHub(t)
	for _, leaf := range roleMapLeaves() {
		checkLeafRoles(t, h, leaf.args, []string{"chat:1", "chat:2"}, []string{"chat:3", "chat:4"})
	}
}

func TestEveryRoleLeafGoesToTheRunningDaemonAndOnlyItsChangesAreWrites(t *testing.T) {
	reg := productionRegistry(t)
	for _, leaf := range roleLeaves() {
		want := leafRoute{daemon: command.DaemonIfRunning, writes: leaf.writes}
		if routing := mountedRoute(t, reg, leaf.path); routing != want {
			t.Fatalf("%v routed as %+v, want %+v", leaf.path, routing, want)
		}
	}
}

func TestNeitherASessionNorAStewardRunsARoleLeafOrPutsItToTheOperator(t *testing.T) {
	st := authzState(t, []state.Session{{Name: "revue"}, {Name: "lead"}}, map[string]string{authz.SessionPrefix + "lead": "steward"})
	h := authzHubOver(t, st, productionRegistry(t))
	for _, session := range []string{"revue", "lead"} {
		ctx := authz.WithPrincipal(context.Background(), authz.SessionPrincipal(session))
		for _, leaf := range roleLeaves() {
			if kind, typed := hubRefusal(ctx, h, leaf.args); !typed || kind != authz.RefusalNeverForSession {
				t.Fatalf("session %s running %v: refusal = %v, want never-for-session", session, leaf.path, kind)
			}
			request := authz.RequestOf(h.reg.Index().Verb(leaf.path))
			request.Principal = authz.SessionPrincipal(session)
			for _, holder := range []authz.Holder{authz.Agent(), authz.Steward()} {
				if authz.Escalable(request, holder) {
					t.Fatalf("a %s session may put %v to the operator", holder, leaf.path)
				}
			}
		}
	}
}

func TestUntilARoleTableExistsOnlyTheLocalOperatorRunsARoleLeaf(t *testing.T) {
	callers := []struct {
		name      string
		state     *state.State
		principal string
	}{
		{"a call without identity", authzState(t, nil, nil), ""},
		{"a linked human", roleLessInstallWithLinkedHuman(t), "chat:1"},
	}
	for _, caller := range callers {
		h := authzHubOver(t, caller.state, productionRegistry(t))
		ctx := context.Background()
		if caller.principal != "" {
			ctx = contracts.WithPrincipal(ctx, caller.principal)
		}
		for _, leaf := range roleLeaves() {
			if _, err := h.door.authorize(ctx, leaf.args); !errors.Is(err, accesscmd.ErrNeedsLocal) {
				t.Fatalf("%s running %v without a role table: err = %v, want accesscmd.ErrNeedsLocal", caller.name, leaf.path, err)
			}
			if _, err := h.door.authorize(WithLocalOperator(context.Background()), leaf.args); err != nil {
				t.Fatalf("the local operator was refused %v without a role table: %v", leaf.path, err)
			}
		}
	}
}

func TestAChatIdentityWithoutRoleIsGivenTheGenericRefusalOnARoleLeaf(t *testing.T) {
	st := authzState(t, []state.Session{{Name: "revue", Person: "sam"}}, nil)
	unroledGateway(t, st)
	h := withRoleFamily(t, authzHub(t, st))
	for _, leaf := range roleLeaves() {
		_, err := h.Dispatch(contracts.WithPrincipal(context.Background(), linkedChatIdentity), leaf.args)
		if !errors.Is(err, contracts.ErrAccessRefused) {
			t.Fatalf("%v: the refusal gave %v, want ErrAccessRefused", leaf.path, err)
		}
		if got := err.Error(); got != accessGenericEN {
			t.Fatalf("%v: reason = %q, want %q", leaf.path, got, accessGenericEN)
		}
		assertNoRoleNames(t, err.Error())
	}
}
