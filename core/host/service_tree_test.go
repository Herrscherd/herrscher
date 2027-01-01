package host

import (
	"context"
	"errors"
	"slices"
	"testing"
	"testing/synctest"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher/core/internal/access/admission"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/approval/approvaldesk"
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
			if _, err := h.door.authorize(contracts.WithPrincipal(context.Background(), principal), args); err != nil {
				t.Fatalf("%s was refused %v through the hub: %v", principal, args[:2], err)
			}
		}
		for _, principal := range []string{"chat:3", "chat:4"} {
			if kind, typed := hubRefusal(contracts.WithPrincipal(context.Background(), principal), h, args); !typed || kind != authz.RefusalNeedsRole {
				t.Fatalf("%s running %v: refusal = %v, want needs-role", principal, args[:2], kind)
			}
		}
		if routing := mountedRoute(t, reg, args[:2]); !routing.writes || routing.daemon != command.DaemonNone || routing.stateLocked {
			t.Fatalf("%v routed as %+v, want an unlocked write run where it is called", args[:2], routing)
		}
	}
}

func TestASessionAloneIsRefusedAServiceLeafAndAStewardRunsIt(t *testing.T) {
	reg := productionRegistry(t)
	st := authzState(t, []state.Session{{Name: "revue"}, {Name: "lead"}}, map[string]string{authz.SessionPrefix + "lead": "steward"})
	h := authzHubOver(t, st, reg)
	for _, args := range serviceVerbs() {
		if kind, typed := hubRefusal(authz.WithPrincipal(context.Background(), authz.SessionPrincipal("revue")), h, args); !typed || kind != authz.RefusalSessionAlone {
			t.Fatalf("a session running %v: refusal = %v, want session-alone", args[:2], kind)
		}
		if _, err := h.door.authorize(authz.WithPrincipal(context.Background(), authz.SessionPrincipal("lead")), args); err != nil {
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
	return authzHubOver(t, st, productionRegistry(t), func(needs *hubNeeds) { needs.selfRestarts = newSelfRestarts(st) }), st
}

func TestAStewardRestartsTheDaemonOncePerWindowThroughEitherServiceLeaf(t *testing.T) {
	for _, args := range serviceVerbs() {
		h, _ := stewardsHub(t, "lead")
		steward := authz.WithPrincipal(context.Background(), authz.SessionPrincipal("lead"))
		if _, err := h.door.authorize(steward, args); err != nil {
			t.Fatalf("the steward's first %v was refused: %v", args[:2], err)
		}
		for _, again := range serviceVerbs() {
			var denied *admission.DeniedError
			if _, err := h.door.authorize(steward, again); !errors.As(err, &denied) {
				t.Fatalf("after %v, the steward's %v inside the window gave %v, want a refusal", args[:2], again[:2], err)
			}
		}
		if _, err := h.door.authorize(steward, []string{"set", "lang", "--lang", "fr"}); err != nil {
			t.Fatalf("set lang, which does not restart the daemon, was held to the restart window: %v", err)
		}
	}
}

func TestAFailedServiceUpdateDropsTheResumeOfTheRestartItAskedFor(t *testing.T) {
	h, st := stewardsHub(t, "lead", "other")
	if _, err := h.door.authorize(authz.WithPrincipal(context.Background(), authz.SessionPrincipal("other")), serviceRestart()); err != nil {
		t.Fatalf("another steward's restart was refused: %v", err)
	}
	if _, err := h.Dispatch(authz.WithPrincipal(context.Background(), authz.SessionPrincipal("lead")), serviceUpdate()); err == nil {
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

func approvedSessionHub(t *testing.T) (*hub, *state.State, *approvaldesk.Desk) {
	t.Helper()
	st := authzState(t, []state.Session{{Name: "revue"}, {Name: "other"}}, map[string]string{authz.SessionPrefix + "other": "steward"})
	approvals := testApprovals(t)
	h := authzHubOver(t, st, productionRegistry(t), func(needs *hubNeeds) {
		needs.selfRestarts = newSelfRestarts(st)
		needs.asked = consentOver(st, approvals)
	})
	return h, st, approvals
}

func allowNextApproval(t *testing.T, approvals *approvaldesk.Desk) {
	t.Helper()
	id := awaitPending(t, approvals, 1)[0].ID
	if !answerApproval(approvals, id, approval.Allow) {
		t.Fatal("the operator's allow did not reach the pending approval")
	}
}

func authorizeAllowed(t *testing.T, h *hub, approvals *approvaldesk.Desk, args []string) (admission.Grant, error) {
	t.Helper()
	type outcome struct {
		admitted admission.Grant
		err      error
	}
	results := make(chan outcome, 1)
	go func() {
		admitted, err := h.door.authorize(authz.WithPrincipal(context.Background(), authz.SessionPrincipal("revue")), args)
		results <- outcome{admitted, err}
	}()
	allowNextApproval(t, approvals)
	result := <-results
	return result.admitted, result.err
}

func TestASessionTheOperatorAllowsToRestartTheDaemonIsHeldToTheRestartWindow(t *testing.T) {
	for _, args := range serviceVerbs() {
		synctest.Test(t, func(t *testing.T) {
			h, _, approvals := approvedSessionHub(t)
			admitted, err := authorizeAllowed(t, h, approvals, args)
			if err != nil {
				t.Fatalf("the session's %v, allowed by the operator, was refused: %v", args[:2], err)
			}
			if admitted.Means != admission.Asked || !admitted.Restarts {
				t.Fatalf("the session's allowed %v was admitted as %+v, want an asked run that restarts the daemon", args[:2], admitted)
			}
			for _, again := range serviceVerbs() {
				var denied *admission.DeniedError
				if _, err := authorizeAllowed(t, h, approvals, again); !errors.As(err, &denied) {
					t.Fatalf("after an allowed %v, the session's allowed %v inside the window gave %v, want a refusal", args[:2], again[:2], err)
				}
			}
		})
	}
}

func TestAFailedServiceUpdateTheOperatorAllowedDropsItsResume(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h, st, approvals := approvedSessionHub(t)
		if _, err := h.door.authorize(authz.WithPrincipal(context.Background(), authz.SessionPrincipal("other")), serviceRestart()); err != nil {
			t.Fatalf("the steward's restart was refused: %v", err)
		}
		results := make(chan error, 1)
		go func() {
			_, err := h.Dispatch(authz.WithPrincipal(context.Background(), authz.SessionPrincipal("revue")), serviceUpdate())
			results <- err
		}()
		allowNextApproval(t, approvals)
		if err := <-results; err == nil {
			t.Fatal("a service update with no source checkout succeeded")
		}
		resumes, err := st.TakeRestartResumes()
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(resumes, []string{"other"}) {
			t.Fatalf("resumes = %v, want only the steward whose restart was not run, the allowed update that failed dropped", resumes)
		}
	})
}
