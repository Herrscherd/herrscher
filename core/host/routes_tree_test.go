package host

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/internal/access/admission"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/devices/devicescmd"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestAViewerRunsTheMountedRoutesAndWritesNothing(t *testing.T) {
	reg := productionRegistry(t)
	viewer := contracts.WithPrincipal(context.Background(), "chat:1")
	h := authzHubOver(t, authzState(t, nil, map[string]string{"chat:1": "viewer"}), reg)
	if _, err := h.door.authorize(viewer, []string{devicescmd.RoutesName}); err != nil {
		t.Fatalf("a viewer was refused routes through the hub: %v", err)
	}
	if route := mountedRoute(t, reg, []string{devicescmd.RoutesName}); route.writes {
		t.Fatalf("routes routed as a write: %+v", route)
	}
}

func TestAStewardReadsTheMountedRoutesAndASessionOnlyWhenTheOperatorAllowsIt(t *testing.T) {
	reg := productionRegistry(t)
	routes := []string{devicescmd.RoutesName}
	synctest.Test(t, func(t *testing.T) {
		st := authzState(t, []state.Session{{Name: "revue"}, {Name: "lead"}}, map[string]string{authz.SessionPrefix + "lead": "steward"})
		h := authzHubOver(t, st, reg)
		if _, err := h.door.authorize(authz.WithPrincipal(context.Background(), authz.SessionPrincipal("lead")), routes); err != nil {
			t.Fatalf("a steward was refused routes through the hub: %v", err)
		}
		_, err := h.door.authorize(authz.WithPrincipal(context.Background(), authz.SessionPrincipal("revue")), routes)
		refusal, typed := errors.AsType[*admission.DeniedError](err)
		if !typed || refusal.Refusal.Kind != authz.RefusalSessionAlone {
			t.Fatalf("a session reading the routes without a desk: err = %v, want a session-alone refusal", err)
		}
		approvalTab := testApprovals(t)
		h = authzHubOver(t, st, reg, askingThrough(consentOver(st, approvalTab)))
		results := make(chan error, 1)
		go func() {
			_, err := h.door.authorize(authz.WithPrincipal(context.Background(), authz.SessionPrincipal("revue")), routes)
			results <- err
		}()
		id := awaitPending(t, approvalTab, 1)[0].ID
		if !answerApproval(approvalTab, id, approval.Allow) {
			t.Fatal("the operator's allow did not reach the pending approval")
		}
		if err := <-results; err != nil {
			t.Fatalf("a session's routes, allowed by the operator, was refused: %v", err)
		}
	})
}
