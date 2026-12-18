package host

import (
	"bytes"
	"context"
	"slices"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestAViewerRunsTheMountedSkillListAndWritesNothing(t *testing.T) {
	reg := productionRegistry(t)
	listPath := []string{skillFamily, skillListName}
	viewer := contracts.WithPrincipal(context.Background(), "chat:1")
	h := authzHubOver(t, authzState(t, nil, map[string]string{"chat:1": "viewer"}), reg)
	if _, err := h.authorize(viewer, append(slices.Clone(listPath), "--limit", "5")); err != nil {
		t.Fatalf("a viewer was refused skill list through the hub: %v", err)
	}
	if _, err := h.authorize(viewer, []string{"session", "send"}); err == nil {
		t.Fatal("a viewer sent into a session through the hub")
	}
	if route := commandRouteOf(reg.Index(), mountedLeaf(t, reg, listPath)); route.writes {
		t.Fatalf("skill list routed as a write: %+v", route)
	}
}

func TestASessionAndAStewardRunTheMountedSkillList(t *testing.T) {
	reg := productionRegistry(t)
	st := authzState(t, []state.Session{{Name: "revue"}, {Name: "lead"}}, map[string]string{authz.SessionPrefix + "lead": "steward"})
	h := authzHubOver(t, st, reg)
	for _, session := range []string{"revue", "lead"} {
		if _, err := h.authorize(withSessionPrincipal(context.Background(), session), []string{skillFamily, skillListName}); err != nil {
			t.Fatalf("session %q was refused skill list through the hub: %v", session, err)
		}
	}
}

func TestAPluginMemoryVerbIsAdmittedUnderTheOpenSkillFamilyAndSetAsideUnderAClosedNativeFamily(t *testing.T) {
	var warnings bytes.Buffer
	open := []string{skillFamily, "probe"}
	closed := []string{uiFamily, "probe"}
	reg, err := buildRegistryWithPluginMemoryVerbs(t, i18n.English, &warnings, neutralMemoryVerbAt(open, adminAccess()), neutralMemoryVerbAt(closed, adminAccess()))
	if err != nil {
		t.Fatalf("the host did not start: %v", err)
	}
	if path, _, taken := reg.Index().Resolve(open); !taken || !slices.Equal(path, open) || !reg.Contributed(path) {
		t.Fatalf("the plugin memory verb under skill is not the verb that runs: path %v, taken %v", path, taken)
	}
	if path, _, taken := reg.Index().Resolve(closed); taken && slices.Equal(path, closed) {
		t.Fatal("the plugin memory verb under the closed ui family was admitted")
	}
	if !strings.Contains(warnings.String(), strings.Join(closed, " ")) || strings.Contains(warnings.String(), strings.Join(open, " ")) {
		t.Fatalf("the notices do not set aside the ui verb alone: %q", warnings.String())
	}
}
