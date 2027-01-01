package host

import (
	"context"
	"errors"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher/core/internal/access/admission"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/vault/vaultcmd"
)

type vaultLeafCall struct {
	path   []string
	args   []string
	writes bool
}

func vaultLeaves() []vaultLeafCall {
	return []vaultLeafCall{
		{path: []string{vaultcmd.FamilyName, "set"}, args: []string{vaultcmd.FamilyName, "set", "--name", "arbor-main"}, writes: true},
		{path: []string{vaultcmd.FamilyName, "rm"}, args: []string{vaultcmd.FamilyName, "rm", "--name", "arbor-main"}, writes: true},
		{path: []string{vaultcmd.FamilyName, "rotate"}, args: []string{vaultcmd.FamilyName, "rotate"}, writes: true},
		{path: []string{vaultcmd.FamilyName, "list"}, args: []string{vaultcmd.FamilyName, "list"}},
		{path: []string{vaultcmd.FamilyName, vaultcmd.VerbExport}, args: []string{vaultcmd.FamilyName, vaultcmd.VerbExport, "--to", classicRecipient}, writes: true},
	}
}

func vaultHubFor(t *testing.T) *hub {
	t.Helper()
	st := authzState(t, nil, map[string]string{"chat:1": "owner", "chat:2": "operator", "chat:3": "member", "chat:4": "viewer"})
	return authzHubOver(t, st, productionRegistry(t))
}

func TestOnlyTheOwnerRunsEveryVaultLeaf(t *testing.T) {
	h := vaultHubFor(t)
	for _, leaf := range vaultLeaves() {
		checkLeafRoles(t, h, leaf.args, []string{"chat:1"}, []string{"chat:2", "chat:3", "chat:4"})
	}
}

func TestTheOperatorIsToldTheOwnerRoleForAVaultLeaf(t *testing.T) {
	h := vaultHubFor(t)
	_, err := h.door.authorize(contracts.WithPrincipal(context.Background(), "chat:2"), vaultLeaves()[0].args)
	refusal, typed := errors.AsType[*admission.DeniedError](err)
	if !typed || refusal.Refusal.Needed != authz.RoleOwner {
		t.Fatalf("the operator running vault set: refusal = %v, want the owner role named", err)
	}
}

func TestNeitherASessionNorAStewardRunsAVaultLeafOrPutsItToTheOperator(t *testing.T) {
	st := authzState(t, []state.Session{{Name: "revue"}, {Name: "lead"}}, map[string]string{authz.SessionPrefix + "lead": "steward"})
	h := authzHubOver(t, st, productionRegistry(t))
	for _, session := range []string{"revue", "lead"} {
		ctx := authz.WithPrincipal(context.Background(), authz.SessionPrincipal(session))
		for _, leaf := range vaultLeaves() {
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

func TestEveryVaultLeafRunsWhereItIsCalledAndOnlyItsChangesAreWrites(t *testing.T) {
	reg := productionRegistry(t)
	for _, leaf := range vaultLeaves() {
		want := leafRoute{daemon: command.DaemonNone, writes: leaf.writes}
		if routing := mountedRoute(t, reg, leaf.path); routing != want {
			t.Fatalf("%v routed as %+v, want %+v", leaf.path, routing, want)
		}
	}
}
