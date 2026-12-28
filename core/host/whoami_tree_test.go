package host

import (
	"context"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestAViewerRunsTheMountedWhoamiLeafAndWritesNothing(t *testing.T) {
	reg := productionRegistry(t)
	viewer := contracts.WithPrincipal(context.Background(), "chat:1")
	h := authzHubOver(t, authzState(t, nil, map[string]string{"chat:1": "viewer"}), reg)
	if _, err := h.door.authorize(viewer, []string{"whoami"}); err != nil {
		t.Fatalf("a viewer was refused whoami through the hub: %v", err)
	}
	if _, err := h.door.authorize(viewer, []string{"session", "send"}); err == nil {
		t.Fatal("a viewer sent into a session through the hub")
	}
	if route := mountedRoute(t, reg, []string{"whoami"}); route.writes {
		t.Fatalf("whoami routed as a write: %+v", route)
	}
}

func TestASessionAndAStewardRunTheMountedWhoamiLeaf(t *testing.T) {
	reg := productionRegistry(t)
	st := authzState(t, []state.Session{{Name: "revue"}, {Name: "lead"}}, map[string]string{authz.SessionPrefix + "lead": "steward"})
	h := authzHubOver(t, st, reg)
	for _, session := range []string{"revue", "lead"} {
		if _, err := h.door.authorize(authz.WithPrincipal(context.Background(), authz.SessionPrincipal(session)), []string{"whoami"}); err != nil {
			t.Fatalf("session %q was refused whoami through the hub: %v", session, err)
		}
	}
}
