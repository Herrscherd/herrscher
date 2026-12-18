package host

import (
	"context"
	"io"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
)

func TestAViewerRunsTheMountedHealthLeafAndWritesNothing(t *testing.T) {
	options := Options{Runtime: testRuntime(t), StatePath: t.TempDir() + "/s.json", DefaultCmd: "banyan", Language: i18n.English, Warnings: io.Discard}
	reg, err := NewRegistry(t.Context(), clitext.NewMessages(), NewMessages(), nil, options)
	if err != nil {
		t.Fatalf("the production registry refused to start: %v", err)
	}
	viewer := contracts.WithPrincipal(context.Background(), "chat:1")
	h := authzHubOver(t, authzState(t, nil, map[string]string{"chat:1": "viewer"}), reg)
	if _, err := h.authorize(viewer, []string{"health"}); err != nil {
		t.Fatalf("a viewer was refused health through the hub: %v", err)
	}
	if _, err := h.authorize(viewer, []string{"session", "send"}); err == nil {
		t.Fatal("a viewer sent into a session through the hub")
	}
	if route := commandRouteOf(reg.Index(), mountedLeaf(t, reg, []string{"health"})); route.writes {
		t.Fatalf("health routed as a write: %+v", route)
	}
}
