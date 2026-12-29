package host

import (
	"context"
	"errors"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher/core/internal/access/admission"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/devices/devicescmd"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

type deviceLeafCall struct {
	path   []string
	args   []string
	writes bool
}

func deviceOperatorLeaves() []deviceLeafCall {
	return []deviceLeafCall{
		{path: []string{devicescmd.FamilyName, "pair"}, args: []string{devicescmd.FamilyName, "pair"}, writes: true},
		{path: []string{devicescmd.FamilyName, "deny"}, args: []string{devicescmd.FamilyName, "deny", "ABCDE-FGHJK"}, writes: true},
		{path: []string{devicescmd.FamilyName, "list"}, args: []string{devicescmd.FamilyName, "list"}},
		{path: []string{devicescmd.FamilyName, "revoke"}, args: []string{devicescmd.FamilyName, "revoke", "0123"}, writes: true},
	}
}

func deviceApproveLeaf() deviceLeafCall {
	return deviceLeafCall{path: []string{devicescmd.FamilyName, "approve"}, args: []string{devicescmd.FamilyName, "approve", "ABCDE-FGHJK"}, writes: true}
}

func deviceLeaves() []deviceLeafCall {
	return append(deviceOperatorLeaves(), deviceApproveLeaf())
}

func withDeviceFamily(t *testing.T, h *hub) *hub {
	t.Helper()
	mountTestDevices(t, h.reg, h.st, time.Now, listeningDevices)
	return h
}

func deviceHub(t *testing.T) *hub {
	t.Helper()
	st := authzState(t, nil, map[string]string{"chat:1": "owner", "chat:2": "operator", "chat:3": "member", "chat:4": "viewer"})
	return authzHubOver(t, st, productionRegistry(t))
}

func TestAnOperatorRunsEveryDeviceLeafButApproveWhileAMemberAndAViewerRunNone(t *testing.T) {
	h := deviceHub(t)
	for _, leaf := range deviceOperatorLeaves() {
		checkLeafRoles(t, h, leaf.args, []string{"chat:1", "chat:2"}, []string{"chat:3", "chat:4"})
	}
}

func TestOnlyTheOwnerApprovesADeviceAndTheOperatorIsToldTheOwnerRole(t *testing.T) {
	h := deviceHub(t)
	approve := deviceApproveLeaf()
	checkLeafRoles(t, h, approve.args, []string{"chat:1"}, []string{"chat:2", "chat:3", "chat:4"})
	_, err := h.door.authorize(contracts.WithPrincipal(context.Background(), "chat:2"), approve.args)
	refusal, typed := errors.AsType[*admission.DeniedError](err)
	if !typed || refusal.Refusal.Needed != authz.RoleOwner {
		t.Fatalf("the operator approving a device: refusal = %v, want the owner role named", err)
	}
}

func TestEveryDeviceLeafRunsWhereItIsCalledAndOnlyItsChangesAreWrites(t *testing.T) {
	reg := productionRegistry(t)
	for _, leaf := range deviceLeaves() {
		want := leafRoute{daemon: command.DaemonNone, writes: leaf.writes}
		if routing := mountedRoute(t, reg, leaf.path); routing != want {
			t.Fatalf("%v routed as %+v, want %+v", leaf.path, routing, want)
		}
	}
}

func TestNeitherASessionNorAStewardRunsADeviceLeafOrPutsItToTheOperator(t *testing.T) {
	st := authzState(t, []state.Session{{Name: "revue"}, {Name: "lead"}}, map[string]string{authz.SessionPrefix + "lead": "steward"})
	h := authzHubOver(t, st, productionRegistry(t))
	for _, session := range []string{"revue", "lead"} {
		ctx := authz.WithPrincipal(context.Background(), authz.SessionPrincipal(session))
		for _, leaf := range deviceLeaves() {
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

func TestUntilARoleTableExistsOnlyTheLocalOperatorRunsADeviceLeaf(t *testing.T) {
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
		for _, leaf := range deviceLeaves() {
			if _, err := h.door.authorize(ctx, leaf.args); !errors.Is(err, devicescmd.ErrNeedsRoles) {
				t.Fatalf("%s running %v without a role table: err = %v, want devicescmd.ErrNeedsRoles", caller.name, leaf.path, err)
			}
			if _, err := h.door.authorize(WithLocalOperator(context.Background()), leaf.args); err != nil {
				t.Fatalf("the local operator was refused %v without a role table: %v", leaf.path, err)
			}
		}
	}
}

func TestAChatIdentityWithoutRoleIsToldADeviceLeafNeedsARoleWithoutItsName(t *testing.T) {
	st := authzState(t, []state.Session{{Name: "revue", Person: "sam"}}, nil)
	unroledGateway(t, st)
	h := withDeviceFamily(t, authzHub(t, st))
	for _, leaf := range deviceLeaves() {
		_, err := h.Dispatch(contracts.WithPrincipal(context.Background(), linkedChatIdentity), leaf.args)
		if !errors.Is(err, contracts.ErrAccessRefused) {
			t.Fatalf("%v: the refusal gave %v, want ErrAccessRefused", leaf.path, err)
		}
		if got := err.Error(); got != accessNeedsRoleEN {
			t.Fatalf("%v: reason = %q, want %q", leaf.path, got, accessNeedsRoleEN)
		}
		assertNamesAbsent(t, err.Error(), "revue", "sam", "alex", linkedChatIdentity)
		assertNoRoleNames(t, err.Error())
	}
}
