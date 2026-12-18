package host

import (
	"context"
	"errors"
	"slices"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func serviceRestart() []string { return []string{"service", "restart"} }

func serviceUpdate() []string { return []string{"service", "update", "--no-pull"} }

func serviceVerbs() [][]string { return [][]string{serviceRestart(), serviceUpdate()} }

func TestOnlyAnOperatorRestartsOrRebuildsTheDaemonThroughTheMountedServiceLeaves(t *testing.T) {
	reg := productionRegistry(t)
	h := authzHubOver(t, authzState(t, nil, map[string]string{"chat:1": "owner", "chat:2": "operator", "chat:3": "member", "chat:4": "viewer"}), reg)
	for _, args := range serviceVerbs() {
		for _, principal := range []string{"chat:1", "chat:2"} {
			if _, err := h.authorize(contracts.WithPrincipal(context.Background(), principal), args); err != nil {
				t.Fatalf("%s was refused %v through the hub: %v", principal, args[:2], err)
			}
		}
		for _, principal := range []string{"chat:3", "chat:4"} {
			if kind, typed := hubRefusal(contracts.WithPrincipal(context.Background(), principal), h, args); !typed || kind != authz.RefusalNeedsRole {
				t.Fatalf("%s running %v: refusal = %v, want needs-role", principal, args[:2], kind)
			}
		}
		if routing := commandRouteOf(reg.Index(), mountedLeaf(t, reg, args[:2])); !routing.writes || routing.daemon != contracts.DaemonNone || routing.stateLocked {
			t.Fatalf("%v routed as %+v, want an unlocked write run where it is called", args[:2], routing)
		}
	}
}

func TestASessionPutsAServiceLeafToTheOperatorAndAStewardRunsIt(t *testing.T) {
	reg := productionRegistry(t)
	st := authzState(t, []state.Session{{Name: "revue"}, {Name: "lead"}}, map[string]string{authz.SessionPrefix + "lead": "steward"})
	h := authzHubOver(t, st, reg)
	for _, args := range serviceVerbs() {
		if kind, typed := hubRefusal(withSessionPrincipal(context.Background(), "revue"), h, args); !typed || kind != authz.RefusalSessionAlone {
			t.Fatalf("a session running %v: refusal = %v, want session-alone", args[:2], kind)
		}
		request := authz.RequestOf(reg.Index().Verb(args[:2]))
		request.Principal = authz.SessionPrincipal("revue")
		if !authz.Escalable(request, authz.Agent()) {
			t.Fatalf("a session's %v is not put to the operator", args[:2])
		}
		if _, err := h.authorize(withSessionPrincipal(context.Background(), "lead"), args); err != nil {
			t.Fatalf("a steward was refused %v through the hub: %v", args[:2], err)
		}
	}
}

func stewardsHub(t *testing.T, stewards ...string) (*hub, *state.State) {
	t.Helper()
	sessions := make([]state.Session, 0, len(stewards))
	roles := make(map[string]string, len(stewards))
	for _, name := range stewards {
		sessions = append(sessions, state.Session{Name: name})
		roles[authz.SessionPrefix+name] = "steward"
	}
	st := authzState(t, sessions, roles)
	h := authzHubOver(t, st, productionRegistry(t))
	h.selfRestarts = newSelfRestarts(st)
	return h, st
}

func TestAStewardRestartsTheDaemonOncePerWindowThroughEitherServiceLeaf(t *testing.T) {
	for _, args := range serviceVerbs() {
		h, _ := stewardsHub(t, "lead")
		steward := withSessionPrincipal(context.Background(), "lead")
		if _, err := h.authorize(steward, args); err != nil {
			t.Fatalf("the steward's first %v was refused: %v", args[:2], err)
		}
		for _, again := range serviceVerbs() {
			var denied *accessDeniedError
			if _, err := h.authorize(steward, again); !errors.As(err, &denied) {
				t.Fatalf("after %v, the steward's %v inside the window gave %v, want a refusal", args[:2], again[:2], err)
			}
		}
		if _, err := h.authorize(steward, []string{"set", "lang", "--lang", "fr"}); err != nil {
			t.Fatalf("set lang, which does not restart the daemon, was held to the restart window: %v", err)
		}
	}
}

func TestAFailedServiceUpdateDropsTheResumeOfTheRestartItAskedFor(t *testing.T) {
	h, st := stewardsHub(t, "lead", "other")
	if _, err := h.authorize(withSessionPrincipal(context.Background(), "other"), serviceRestart()); err != nil {
		t.Fatalf("another steward's restart was refused: %v", err)
	}
	if _, err := h.Dispatch(withSessionPrincipal(context.Background(), "lead"), serviceUpdate()); err == nil {
		t.Fatal("a service update with no source checkout succeeded")
	}
	resumes, err := st.TakeRestartResumes()
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(resumes, []string{"other"}) {
		t.Fatalf("resumes = %v, want only the steward whose restart was not run, the failed update dropped", resumes)
	}
}
