package host

import (
	"context"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/usage/usagecmd"
)

func TestAViewerRunsTheMountedUsageLeafAndWritesNothing(t *testing.T) {
	reg := productionRegistry(t)
	viewer := contracts.WithPrincipal(context.Background(), "chat:1")
	h := authzHubOver(t, authzState(t, nil, map[string]string{"chat:1": "viewer"}), reg)
	if _, err := h.door.authorize(viewer, []string{usagecmd.Name, "--range", "7d"}); err != nil {
		t.Fatalf("a viewer was refused usage through the hub: %v", err)
	}
	if _, err := h.door.authorize(viewer, []string{"session", "send"}); err == nil {
		t.Fatal("a viewer sent into a session through the hub")
	}
	if route := mountedRoute(t, reg, []string{usagecmd.Name}); route.writes {
		t.Fatalf("usage routed as a write: %+v", route)
	}
}

func TestASessionAndAStewardRunTheMountedUsageLeaf(t *testing.T) {
	reg := productionRegistry(t)
	st := authzState(t, []state.Session{{Name: "revue"}, {Name: "lead"}}, map[string]string{authz.SessionPrefix + "lead": "steward"})
	h := authzHubOver(t, st, reg)
	for _, session := range []string{"revue", "lead"} {
		if _, err := h.door.authorize(authz.WithPrincipal(context.Background(), authz.SessionPrincipal(session)), []string{usagecmd.Name}); err != nil {
			t.Fatalf("session %q was refused usage through the hub: %v", session, err)
		}
	}
}
