package host

import (
	"context"
	"io"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func productionRegistryForWhoami(t *testing.T) *cli.Registry {
	t.Helper()
	options := Options{Runtime: testRuntime(t), StatePath: t.TempDir() + "/s.json", DefaultCmd: "banyan", Language: i18n.English, Warnings: io.Discard}
	reg, err := NewRegistry(t.Context(), clitext.NewMessages(), NewMessages(), nil, options)
	if err != nil {
		t.Fatalf("the production registry refused to start: %v", err)
	}
	return reg
}

func TestAViewerRunsTheMountedWhoamiLeafAndWritesNothing(t *testing.T) {
	reg := productionRegistryForWhoami(t)
	viewer := contracts.WithPrincipal(context.Background(), "chat:1")
	h := authzHubOver(t, authzState(t, nil, map[string]string{"chat:1": "viewer"}), reg)
	if _, err := h.authorize(viewer, []string{"whoami"}); err != nil {
		t.Fatalf("a viewer was refused whoami through the hub: %v", err)
	}
	if _, err := h.authorize(viewer, []string{"session", "send"}); err == nil {
		t.Fatal("a viewer sent into a session through the hub")
	}
	if route := commandRouteOf(reg.Index(), mountedLeaf(t, reg, []string{"whoami"})); route.writes {
		t.Fatalf("whoami routed as a write: %+v", route)
	}
}

func TestASessionAndAStewardRunTheMountedWhoamiLeaf(t *testing.T) {
	reg := productionRegistryForWhoami(t)
	st := authzState(t, []state.Session{{Name: "revue"}, {Name: "lead"}}, map[string]string{authz.SessionPrefix + "lead": "steward"})
	h := authzHubOver(t, st, reg)
	for _, session := range []string{"revue", "lead"} {
		if _, err := h.authorize(withSessionPrincipal(context.Background(), session), []string{"whoami"}); err != nil {
			t.Fatalf("session %q was refused whoami through the hub: %v", session, err)
		}
	}
}
