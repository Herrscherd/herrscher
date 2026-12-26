package sessioncmd

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/session/home"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/testsupport/foldertest"
)

func banyanRoblox(t *testing.T, st *state.State, profiles string) *agent.Store {
	t.Helper()
	foldertest.DeclareServers(t, st, "roblox")
	return foldertest.Agents(t, agent.CreateSpec{Name: "roblox", Soul: "PERSONA", Backend: "banyan"}, profiles)
}

func placeChild(t *testing.T, h *stage, wt *fakeWT, parent string) (string, error) {
	t.Helper()
	dir := t.TempDir()
	wt.path = dir
	if err := h.st.SetHome(home.Ref{ID: "cat1", Type: "category"}); err != nil {
		t.Fatal(err)
	}
	_, err := h.needs().create(localCtx(), args("name", "child", "agent", "roblox", "parent", parent, "project", "repo", "approvals", approval.ModeBypass.String()))
	return dir, err
}

func TestARefusedAgentRollsTheNewWorkspaceBack(t *testing.T) {
	h, _, _, wt, _, st := newStage(t, "")
	h.agents = banyanRoblox(t, st, `{"worker": ["ghost"]}`)
	dir, err := placeChild(t, h, wt, "lead-session")
	if err == nil {
		t.Fatal("an agent whose profile names an unknown server was placed")
	}
	if _, statErr := os.Stat(filepath.Join(dir, backendfixture.WorkspaceFile)); !os.IsNotExist(statErr) {
		t.Fatalf("the workspace was written despite the error: %v", statErr)
	}
	if !slices.Contains(wt.removed, dir) {
		t.Fatalf("worktree not rolled back, removed = %v", wt.removed)
	}
}

func TestAnAgentWithoutBackendIsPreparedForTheBackendItLaunches(t *testing.T) {
	t.Setenv("HERRSCHER_BACKEND", "")
	h, _, _, wt, _, st := newStage(t, "")
	foldertest.DeclareServers(t, st, "roblox")
	h.agents = foldertest.Agents(t, agent.CreateSpec{Name: "roblox", Soul: "PERSONA"}, "")
	launchWorld(h).Commands = map[string]string{"banyan": "banyan"}
	dir, err := placeChild(t, h, wt, "")
	if err != nil {
		t.Fatalf("place an agent without backend: %v", err)
	}
	if !foldertest.ServesSelfTools(t, dir) {
		t.Fatalf("the workspace of an agent without backend misses %s", agent.SelfToolsServer)
	}
}

func TestSessionCreateWorkerBannerNamesTheProfile(t *testing.T) {
	h, _, _, wt, _, st := newStage(t, "category")
	router := &recordingNoticeRouter{}
	h.notices = router
	wt.path = t.TempDir()
	if err := st.SetHome(home.Ref{ID: "cat1", Type: "category"}); err != nil {
		t.Fatal(err)
	}
	h.agents = banyanRoblox(t, st, `{"worker": ["alpha"]}`)
	st.Sessions = []state.Session{{Name: "lead-session"}}
	if _, err := h.needs().create(localCtx(), args("name", "child", "parent", "lead-session", "agent", "roblox")); err != nil {
		t.Fatalf("create failed: %v", err)
	}
	want := "Profile of role worker: loaded alpha, left out beta."
	for _, notice := range router.notices {
		if strings.Contains(renderedNotice(t, notice), want) {
			return
		}
	}
	t.Fatalf("no banner notice names the profile %q among %d notices", want, len(router.notices))
}
