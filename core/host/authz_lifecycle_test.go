package host

import (
	"context"
	"errors"
	"io"
	"testing"
	"testing/synctest"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestAnAgentsSessionEndOfADelegateWaitsForTheOperator(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		st := authzState(t, []state.Session{{Name: "lead"}, {Name: "worker", Parent: "lead"}}, nil)
		approvalTab := newApprovalTableWithNoMountedLeaf(io.Discard)
		sessionTab := newSessionTable(clitext.NewMessages(), clitext.NewMessages(), nil, nil)
		h := lifecycleHub(t, st, approvalTab)
		h.desk = hubDesk(st, approvalTab, sessionTab)
		results := make(chan error, 1)
		go func() {
			_, err := h.authorize(authz.WithPrincipal(context.Background(), authz.SessionPrincipal("lead")), []string{"session", "end", "--name", "worker"})
			results <- err
		}()
		id := awaitPending(t, approvalTab, 1)[0].ID
		if !answerApproval(approvalTab, id, approval.Allow) {
			t.Fatal("the operator's allow did not reach the pending approval")
		}
		if err := <-results; err != nil {
			t.Fatalf("session end of a delegate, allowed by the operator, was refused: %v", err)
		}
	})
}

func TestAHumanMemberNeverRunsASessionLifecycleVerb(t *testing.T) {
	st := authzState(t, []state.Session{{Name: "release"}}, nil)
	h := lifecycleHub(t, st, newApprovalTableWithNoMountedLeaf(io.Discard))
	member := authz.Principal{ID: "chat:1"}
	for _, verb := range []string{"close", "archive", "interrupt", "end"} {
		if _, err := h.authorizeHeld(context.Background(), []string{"session", verb, "--name", "release"}, member, authz.Human(authz.RoleMember)); err == nil {
			t.Fatalf("a member ran session %s", verb)
		}
	}
}

func TestEndAndCloseAreDecidedAlikeForTheOperatorAndAStewardOnItsSubtree(t *testing.T) {
	st := authzState(t, []state.Session{{Name: "lead"}, {Name: "worker", Parent: "lead"}}, map[string]string{authz.SessionPrefix + "lead": "steward"})
	h := lifecycleHub(t, st, newApprovalTableWithNoMountedLeaf(io.Discard))
	operator := authz.Principal{ID: "chat:1"}
	cases := []struct {
		name      string
		principal authz.Principal
		holder    authz.Holder
		session   string
	}{
		{"steward", authz.SessionPrincipal("lead"), authz.Steward(), "lead"},
		{"operator", operator, authz.Human(authz.RoleOperator), ""},
	}
	for _, c := range cases {
		ctx := callerContext(c.session)
		_, closeErr := h.authorizeHeld(ctx, []string{"session", "close", "--name", "worker"}, c.principal, c.holder)
		_, endErr := h.authorizeHeld(ctx, []string{"session", "end", "--name", "worker"}, c.principal, c.holder)
		if (closeErr == nil) != (endErr == nil) {
			t.Fatalf("%s: session end refused=%v, session close refused=%v", c.name, endErr != nil, closeErr != nil)
		}
	}
}

func TestAnAgentsSessionCreateIsRefusedWithItsReason(t *testing.T) {
	st := authzState(t, []state.Session{{Name: "lead"}}, nil)
	h := lifecycleHub(t, st, newApprovalTableWithNoMountedLeaf(io.Discard))
	_, err := h.authorize(authz.WithPrincipal(context.Background(), authz.SessionPrincipal("lead")), []string{"session", "create", "--name", "fresh"})
	refusal, typed := errors.AsType[*accessDeniedError](err)
	if !typed || refusal.Refusal.Kind != authz.RefusalSessionCreate {
		t.Fatalf("an agent's session create: err = %v, want a session create refusal", err)
	}
	if refusal.Refusal.Key == "" {
		t.Fatal("the session create refusal carries no catalog key")
	}
}

func callerContext(session string) context.Context {
	if session == "" {
		return context.Background()
	}
	return authz.WithPrincipal(context.Background(), authz.SessionPrincipal(session))
}
