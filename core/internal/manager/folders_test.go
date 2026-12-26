package manager

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/agent/provision"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/session/home"
	"github.com/Herrscherd/herrscher/core/internal/session/launch"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/state/provisionview"
	"github.com/Herrscherd/herrscher/core/internal/testsupport/foldertest"
)

var errNoFolderHosts = errors.New("the hosts of this test write no folder")

type deskFolders struct{ desk *provision.Desk }

func (f deskFolders) Provision(ctx context.Context, asked Provisioning) (Provisioned, error) {
	outcome, err := f.desk.Provision(ctx, provision.Request{
		Session:       provision.Session{Name: asked.Session, Agent: asked.Agent, Parent: asked.Parent, Host: asked.Host, Folder: asked.Folder, Language: asked.Language},
		AsksApprovals: asked.AsksApprovals,
		Launch: func(ctx context.Context, profile agent.Agent) (provision.Launch, error) {
			launched, err := asked.Launch(ctx, profile)
			return provision.Launch(launched), err
		},
	})
	return Provisioned(outcome), err
}

func (f deskFolders) Refresh(ctx context.Context, name string) error {
	return f.desk.Refresh(ctx, name)
}

func (deskFolders) WriteLimit() time.Duration { return provision.OperationTimeout }

type currentParts struct{ handler *Handler }

func (p currentParts) Get(name string) (agent.Agent, bool) { return p.handler.agents.Get(name) }

func (p currentParts) Vendor(ctx context.Context, runtime launch.Runtime) (string, error) {
	return p.handler.launch.Vendor(ctx, runtime)
}

func (p currentParts) gated(vendor string) bool { return p.handler.approvals.Gated(vendor) }

func (p currentParts) hosts() (provision.Hosts, error) {
	hosts, ok := p.handler.hs.(provision.Hosts)
	if !ok {
		return nil, errNoFolderHosts
	}
	return hosts, nil
}

func (p currentParts) Materialize(ctx context.Context, host string, profile agent.Agent, folder string) error {
	hosts, err := p.hosts()
	if err != nil {
		return err
	}
	return hosts.Materialize(ctx, host, profile, folder)
}

func (p currentParts) MaterializeMCP(ctx context.Context, host, kind string, selection agent.MCPSelection, folder string) error {
	hosts, err := p.hosts()
	if err != nil {
		return err
	}
	return hosts.MaterializeMCP(ctx, host, kind, selection, folder)
}

func foldersOf(t *testing.T, h *Handler) deskFolders {
	t.Helper()
	current := currentParts{h}
	return deskFolders{provision.New(provision.Needs{
		Agents:   current,
		Sessions: provisionview.Sessions{Store: h.st, Vendors: current, Gated: current.gated},
		Hosts:    current,
		Source:   foldertest.Source(t, h.st),
		Messages: h.messages,
		Language: h.currentLanguage,
		Log:      quietLog(),
	})}
}

func banyanRoblox(t *testing.T, st *state.State, profiles string) *agent.Store {
	t.Helper()
	foldertest.DeclareServers(t, st, "roblox")
	return foldertest.Agents(t, agent.CreateSpec{Name: "roblox", Soul: "PERSONA", Backend: "banyan"}, profiles)
}

func placeChild(t *testing.T, h *Handler, wt *fakeWT, parent string) (string, error) {
	t.Helper()
	dir := t.TempDir()
	req := &createRequest{
		name:    "child",
		runtime: launch.Runtime{Agent: "roblox"},
		options: sessionOptions{parent: parent},
		mode:    approval.ModeBypass.String(),
	}
	return dir, h.finishPlacement(t.Context(), req, &placement{wt: wt, repo: "repo", space: workspace{path: dir}})
}

func TestARefusedAgentRollsTheNewWorkspaceBack(t *testing.T) {
	h, _, _, wt, _, st := newTestHandler(t, "")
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
	h, _, _, wt, _, st := newTestHandler(t, "")
	foldertest.DeclareServers(t, st, "roblox")
	h.agents = foldertest.Agents(t, agent.CreateSpec{Name: "roblox", Soul: "PERSONA"}, "")
	launchWorld(h).Commands = map[string]string{"": "banyan"}
	dir, err := placeChild(t, h, wt, "")
	if err != nil {
		t.Fatalf("place an agent without backend: %v", err)
	}
	if !foldertest.ServesSelfTools(t, dir) {
		t.Fatalf("the workspace of an agent without backend misses %s", agent.SelfToolsServer)
	}
}

func TestSessionCreateWorkerBannerNamesTheProfile(t *testing.T) {
	h, _, _, wt, _, st := newTestHandler(t, "category")
	router := &recordingNoticeRouter{}
	h.SetNoticeRouter(router)
	wt.path = t.TempDir()
	if err := st.SetHome(home.Ref{ID: "cat1", Type: "category"}); err != nil {
		t.Fatal(err)
	}
	h.agents = banyanRoblox(t, st, `{"worker": ["alpha"]}`)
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
