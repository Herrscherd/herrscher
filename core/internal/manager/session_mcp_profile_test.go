package manager

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/internal/session/home"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/mcp"
	"github.com/Herrscherd/herrscher/core/internal/session/launch"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func profiledSessionHandler(t *testing.T, profiles string) (*Handler, *fakeWT) {
	t.Helper()
	h, _, _, wt, _, st := newTestHandler(t, "")
	h.agents = profiledStore(t, st, profiles)
	return h, wt
}

func profiledStore(t *testing.T, st *state.State, profiles string) *agent.Store {
	t.Helper()
	store := agent.NewStore(t.TempDir())
	created, err := store.Create(agent.CreateSpec{Name: "roblox", Soul: "PERSONA", Backend: "banyan"})
	if err != nil {
		t.Fatal(err)
	}
	if err := st.AddMCPServers([]mcp.Record{
		{Name: "alpha", Transport: agent.TransportStdio, Command: "alpha-bin", Status: mcp.StatusPending},
		{Name: "beta", Transport: agent.TransportStdio, Command: "beta-bin", Status: mcp.StatusPending},
	}); err != nil {
		t.Fatal(err)
	}
	for _, server := range []string{"alpha", "beta"} {
		if err := st.SetMCPAgentUse("roblox", server, true); err != nil {
			t.Fatal(err)
		}
	}
	if profiles != "" {
		if err := os.WriteFile(filepath.Join(created.Home, "mcp-profiles.json"), []byte(profiles), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return store
}

func TestSessionCreateWorkerBannerNamesTheProfile(t *testing.T) {
	h, _, _, wt, _, st := newTestHandler(t, "category")
	router := &recordingNoticeRouter{}
	h.SetNoticeRouter(router)
	wt.path = t.TempDir()
	if err := st.SetHome(home.Ref{ID: "cat1", Type: "category"}); err != nil {
		t.Fatal(err)
	}
	h.agents = profiledStore(t, st, `{"worker": ["alpha"]}`)
	st.Sessions = []state.Session{{Name: "lead-session"}}
	if _, err := h.sessionCreateRun(localCtx(), args("name", "child", "parent", "lead-session", "agent", "roblox")); err != nil {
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

func provisionChild(t *testing.T, h *Handler, wt *fakeWT, parent string) (string, agent.MCPSelection, error) {
	t.Helper()
	dir := t.TempDir()
	space := workspace{path: dir}
	req := &createRequest{
		name:    "child",
		runtime: launch.Runtime{Agent: "roblox"},
		options: sessionOptions{parent: parent},
		mode:    approval.ModeBypass.String(),
	}
	selection, err := h.provisionAgent(t.Context(), req, wt, "repo", &space)
	return dir, selection, err
}

func mcpServerNames(t *testing.T, dir string) []string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(dir, backendfixture.WorkspaceFile))
	if err != nil {
		t.Fatal(err)
	}
	var document backendfixture.Workspace
	if err := json.Unmarshal(raw, &document); err != nil {
		t.Fatal(err)
	}
	names := make([]string, 0, len(document.Servers))
	for idx := range document.Servers {
		if name := document.Servers[idx].Name; name != agent.SelfToolsServer {
			names = append(names, name)
		}
	}
	return names
}

func TestProvisionWorkerKeepsOnlyTheWorkerServers(t *testing.T) {
	h, wt := profiledSessionHandler(t, `{"worker": ["alpha"]}`)
	dir, selection, err := provisionChild(t, h, wt, "lead-session")
	if err != nil {
		t.Fatal(err)
	}
	if got := mcpServerNames(t, dir); !slices.Equal(got, []string{"alpha"}) {
		t.Fatalf("worker .mcp.json holds %v, want alpha only", got)
	}
	if !selection.Applied || selection.Role != agent.RoleWorker || !slices.Equal(selection.Dropped, []string{"beta"}) {
		t.Fatalf("selection = %+v, want the worker profile applied", selection)
	}
}

func TestProvisionAgentResolvesTheRegistryOnce(t *testing.T) {
	h, wt := profiledSessionHandler(t, `{"worker": ["alpha"]}`)
	resolutions := 0
	h.mcpSource = countingSource(h.mcpSource, &resolutions)
	if _, _, err := provisionChild(t, h, wt, "lead-session"); err != nil {
		t.Fatal(err)
	}
	if resolutions != 1 {
		t.Fatalf("a provisioning pass resolved the MCP registry %d times, want 1", resolutions)
	}
}

func countingSource(source MCPSourceOf, resolutions *int) MCPSourceOf {
	return func(ctx context.Context, scope MCPScope) agent.MCPSource {
		registry := source(ctx, scope)
		return func() ([]agent.MCPServer, error) {
			*resolutions++
			return registry()
		}
	}
}

func TestProvisionTopLevelSessionKeepsEveryServer(t *testing.T) {
	h, wt := profiledSessionHandler(t, `{"worker": ["alpha"]}`)
	dir, selection, err := provisionChild(t, h, wt, "")
	if err != nil {
		t.Fatal(err)
	}
	if got := mcpServerNames(t, dir); !slices.Equal(got, []string{"alpha", "beta"}) {
		t.Fatalf("top level .mcp.json holds %v, want every server", got)
	}
	if selection.Applied {
		t.Fatalf("a top level session has no role: %+v", selection)
	}
}

func TestProvisionUnknownProfileServerRollsBackWithLocalizedError(t *testing.T) {
	cases := []struct {
		name string
		lang i18n.Language
		want string
	}{
		{name: "english", lang: i18n.English, want: `names server "ghost", which the MCP registry does not declare`},
		{name: "french", lang: i18n.French, want: `nomme le serveur « ghost », que le registre MCP ne déclare pas`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h, wt := profiledSessionHandler(t, `{"worker": ["ghost"]}`)
			h.SetLanguageSource(speaking(tc.lang))
			dir, _, err := provisionChild(t, h, wt, "lead-session")
			if err == nil {
				t.Fatal("provisioning must fail on an unknown profile server")
			}
			requireLocalizedDetail(t, err, tc.want)
			if _, statErr := os.Stat(filepath.Join(dir, backendfixture.WorkspaceFile)); !os.IsNotExist(statErr) {
				t.Fatalf(".mcp.json written despite the error: %v", statErr)
			}
			if !slices.Contains(wt.removed, dir) {
				t.Fatalf("worktree not rolled back, removed = %v", wt.removed)
			}
		})
	}
}

func requireLocalizedDetail(t *testing.T, err error, want string) {
	t.Helper()
	var failure failureError
	if !errors.As(err, &failure) {
		t.Fatalf("error is %T, want a failureError", err)
	}
	if got := fmt.Sprint(failure.Notice().Args[0].Value()); !strings.Contains(got, want) {
		t.Fatalf("localized detail = %q, want it to contain %q", got, want)
	}
}

func TestProvisionRejectsAProfileRoleThatIsNotAssignable(t *testing.T) {
	h, wt := profiledSessionHandler(t, `{"lead": ["alpha"]}`)
	h.SetLanguageSource(speaking(i18n.English))
	_, _, err := provisionChild(t, h, wt, "lead-session")
	if err == nil || !strings.Contains(err.Error(), `"lead"`) || !strings.Contains(err.Error(), "worker") {
		t.Fatalf("error = %v, want the key and the accepted roles", err)
	}
}

func TestMCPProfileLineNamesKeptAndDroppedInBothLanguages(t *testing.T) {
	selection := agent.MCPSelection{Role: agent.RoleWorker, Applied: true, Kept: []string{"alpha"}, Dropped: []string{"beta"}}
	notice, ok := mcpProfileNotice(selection)
	if !ok {
		t.Fatal("an applied profile has no notice")
	}
	cases := []struct {
		lang i18n.Language
		want string
	}{
		{lang: i18n.English, want: "Profile of role worker: loaded alpha, left out beta."},
		{lang: i18n.French, want: "Profil du rôle worker : chargés alpha, écartés beta."},
	}
	for _, tc := range cases {
		got, err := contracts.NewRenderer().Render(tc.lang, notice)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(got, tc.want) {
			t.Fatalf("line = %q, want %q", got, tc.want)
		}
	}
	if _, ok := mcpProfileNotice(agent.MCPSelection{Role: agent.RoleWorker}); ok {
		t.Fatal("a session without applied profile has a notice")
	}
}

func TestProvisionWorkerNamesTheDroppedServerToTheModelInEachLanguage(t *testing.T) {
	cases := []struct {
		name string
		lang i18n.Language
		want string
	}{
		{name: "english", lang: i18n.English, want: "the profile of the agent for role worker leaves out beta"},
		{name: "french", lang: i18n.French, want: "le profil de l'agent pour le rôle worker écarte beta"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h, wt := profiledSessionHandler(t, `{"worker": ["alpha"]}`)
			h.SetLanguageSource(speaking(tc.lang))
			dir, _, err := provisionChild(t, h, wt, "lead-session")
			if err != nil {
				t.Fatal(err)
			}
			for _, file := range []string{backendfixture.WorkspaceFile} {
				assertNamesDroppedServer(t, filepath.Join(dir, file), tc.want)
			}
		})
	}
}

func assertNamesDroppedServer(t *testing.T, path, want string) {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.ToLower(string(raw)), want) || !strings.Contains(string(raw), "mcp-profiles.json") {
		t.Fatalf("%s must name the dropped server and its restore route, got:\n%s", path, raw)
	}
}

func TestProvisionWithoutDroppedServerWritesNoMCPNotice(t *testing.T) {
	h, wt := profiledSessionHandler(t, `{"worker": ["alpha"]}`)
	dir, _, err := provisionChild(t, h, wt, "")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, backendfixture.WorkspaceFile))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "mcp-profiles.json") {
		t.Fatalf("a session that keeps every server must carry no MCP notice, got:\n%s", raw)
	}
}
