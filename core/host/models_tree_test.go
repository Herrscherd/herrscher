package host

import (
	"context"
	"errors"
	"io"
	"testing"
	"testing/synctest"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestAViewerRunsTheMountedModelsListAndWritesNothing(t *testing.T) {
	reg := productionRegistry(t)
	viewer := contracts.WithPrincipal(context.Background(), "chat:1")
	h := authzHubOver(t, authzState(t, nil, map[string]string{"chat:1": "viewer"}), reg)
	if _, err := h.authorize(viewer, []string{modelsFamily, modelsListName, "--state", "s.json", "--all"}); err != nil {
		t.Fatalf("a viewer was refused models list through the hub: %v", err)
	}
	if route := mountedRoute(t, reg, []string{modelsFamily, modelsListName}); route.writes {
		t.Fatalf("models list routed as a write: %+v", route)
	}
}

func TestASessionAndAStewardRunTheMountedModelsList(t *testing.T) {
	reg := productionRegistry(t)
	st := authzState(t, []state.Session{{Name: "revue"}, {Name: "lead"}}, map[string]string{authz.SessionPrefix + "lead": "steward"})
	h := authzHubOver(t, st, reg)
	for _, session := range []string{"revue", "lead"} {
		if _, err := h.authorize(authz.WithPrincipal(context.Background(), authz.SessionPrincipal(session)), []string{modelsFamily, modelsListName}); err != nil {
			t.Fatalf("session %q was refused models list through the hub: %v", session, err)
		}
	}
}

func TestOnlyAnOperatorRefreshesTheMountedModels(t *testing.T) {
	reg := productionRegistry(t)
	h := authzHubOver(t, authzState(t, nil, map[string]string{"chat:1": "member", "chat:2": "viewer", "chat:3": "operator"}), reg)
	refresh := []string{modelsFamily, modelsRefreshName, "--state", "s.json"}
	for _, principal := range []string{"chat:1", "chat:2"} {
		_, err := h.authorize(contracts.WithPrincipal(context.Background(), principal), refresh)
		refusal, typed := errors.AsType[*accessDeniedError](err)
		if !typed || refusal.Refusal.Kind != authz.RefusalNeedsRole {
			t.Fatalf("%s refreshing the models: err = %v, want a needs-role refusal", principal, err)
		}
	}
	if _, err := h.authorize(contracts.WithPrincipal(context.Background(), "chat:3"), refresh); err != nil {
		t.Fatalf("an operator was refused models refresh through the hub: %v", err)
	}
	if route := mountedRoute(t, reg, []string{modelsFamily, modelsRefreshName}); !route.writes {
		t.Fatalf("models refresh routed as a read: %+v", route)
	}
}

func TestASessionRefreshesTheMountedModelsOnlyWhenTheOperatorAllowsIt(t *testing.T) {
	reg := productionRegistry(t)
	refresh := []string{modelsFamily, modelsRefreshName}
	synctest.Test(t, func(t *testing.T) {
		st := authzState(t, []state.Session{{Name: "revue"}, {Name: "lead"}}, map[string]string{authz.SessionPrefix + "lead": "steward"})
		h := authzHubOver(t, st, reg)
		if _, err := h.authorize(authz.WithPrincipal(context.Background(), authz.SessionPrincipal("lead")), refresh); err != nil {
			t.Fatalf("a steward was refused models refresh through the hub: %v", err)
		}
		_, err := h.authorize(authz.WithPrincipal(context.Background(), authz.SessionPrincipal("revue")), refresh)
		refusal, typed := errors.AsType[*accessDeniedError](err)
		if !typed || refusal.Refusal.Kind != authz.RefusalSessionAlone {
			t.Fatalf("a session refreshing the models without a desk: err = %v, want a session-alone refusal", err)
		}
		approvalTab := newApprovalTableWithNoMountedLeaf(io.Discard)
		h.desk = hubDesk(st, approvalTab, newSessionTable(clitext.NewMessages(), clitext.NewMessages(), nil, nil))
		results := make(chan error, 1)
		go func() {
			_, err := h.authorize(authz.WithPrincipal(context.Background(), authz.SessionPrincipal("revue")), refresh)
			results <- err
		}()
		id := awaitPending(t, approvalTab, 1)[0].ID
		if !answerApproval(approvalTab, id, approval.Allow) {
			t.Fatal("the operator's allow did not reach the pending approval")
		}
		if err := <-results; err != nil {
			t.Fatalf("a session's models refresh, allowed by the operator, was refused: %v", err)
		}
	})
}
