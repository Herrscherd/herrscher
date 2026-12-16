package host

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/declare"
	"github.com/Herrscherd/herrscher/core/internal/manager"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/transcripts"
)

func TestProjectVerbsAreDecidedByTheRunningDaemon(t *testing.T) {
	var ran []string
	var sent []string
	reg := operatorReg(t, &ran)
	if err := reg.Add(declare.Cmd(contracts.New("project", "list").Do(func(context.Context, contracts.Input) (contracts.Result, error) {
		ran = append(ran, "project list")
		return contracts.DataResult("local"), nil
	}))); err != nil {
		t.Fatalf("Add: %v", err)
	}
	forwardDaemonOwnedCommands(reg, testRuntime(t), "inst", func(_ context.Context, _ string, argv []string) (string, bool, error) {
		sent = argv
		return "[]", true, nil
	}, false)

	out, err := cli.Plain(reg.Dispatch(context.Background(), []string{"project", "list", "--json"}))
	if err != nil {
		t.Fatalf("Dispatch: %v", err)
	}
	if out != "[]" || len(ran) != 0 {
		t.Fatalf("out = %q ran = %v, want the daemon to decide", out, ran)
	}
	if got := strings.Join(sent, " "); got != "project list --json" {
		t.Fatalf("argv = %q, want the invocation rebuilt as typed", got)
	}
}

func TestHubCreateForwardsTheRepo(t *testing.T) {
	spec := contracts.CreateSession{Name: "demo", Project: "shop", Repo: "api"}
	if got := createArgs(spec, "", "")["repo"]; got != "api" {
		t.Fatalf("repo arg = %q, want api", got)
	}
	if _, ok := createArgs(contracts.CreateSession{Name: "demo", Project: "shop"}, "", "")["repo"]; ok {
		t.Fatal("an unset repo must not be sent")
	}
}

func TestSessionInfosCarryTheRepo(t *testing.T) {
	st := state.NewState(t.TempDir() + "/s.json")
	if err := st.AddSessionInSlot(state.Session{Person: state.LocalPersonID, Name: "demo", Project: "shop", Repo: "api"}, nil); err != nil {
		t.Fatal(err)
	}
	if err := st.AddSessionInSlot(state.Session{Person: state.LocalPersonID, Name: "bare", Project: "solo"}, nil); err != nil {
		t.Fatal(err)
	}
	got := make(map[string]string)
	for _, info := range sessionInfos(t.Context(), st, t.TempDir(), transcripts.NewCache(discardLogger()), nil, compactPolicy(0), modelTermsFor(nil)) {
		got[info.Name] = info.Repo
	}
	if got["demo"] != "api" {
		t.Fatalf("repo of demo = %q, want api", got["demo"])
	}
	if got["bare"] != "" {
		t.Fatalf("a session without a repo reports no repo, got %q", got["bare"])
	}
}

func TestWorktreeBranchesUsesTheRepoGiven(t *testing.T) {
	workspace, st := branchesFixture(t)
	other := filepath.Join(workspace, "other")
	gitIn(t.Context(), t, workspace, "init", "-q", "-b", "feature", other)
	commitFrame(t, other, "v2\n")
	if err := st.AddProject(state.Project{Name: "work", Repos: []string{"work", "other"}}); err != nil {
		t.Fatal(err)
	}

	out, err := runBranches(t, branchesRegistry(t, st), "--project=work", "--repo=other", "--json")
	if err != nil {
		t.Fatal(err)
	}
	var view struct {
		Project string `json:"project"`
		Repo    string `json:"repo"`
		Current string `json:"current"`
	}
	if err := json.Unmarshal([]byte(out), &view); err != nil {
		t.Fatalf("output is not JSON: %v\n%s", err, out)
	}
	if view.Project != "work" || view.Repo != "other" || view.Current != "feature" {
		t.Fatalf("view = %+v, want the branches of repo other", view)
	}
}

func TestWorktreeBranchesRefusesAFolderInsideAnotherRepository(t *testing.T) {
	outer := t.TempDir()
	gitIn(t.Context(), t, outer, "init", "-q", "-b", "main")
	commitFrame(t, outer, "v1\n")
	workspace := filepath.Join(outer, "ws")
	if err := os.MkdirAll(filepath.Join(workspace, "inner"), 0o755); err != nil {
		t.Fatal(err)
	}
	st := state.NewState(t.TempDir() + "/s.json")
	if err := st.SetWorkspace(workspace); err != nil {
		t.Fatal(err)
	}

	if out, err := runBranches(t, branchesRegistry(t, st), "--project=inner", "--json"); err == nil {
		t.Fatalf("a folder inside another repository accepted as a workspace repository: %s", out)
	}
}

func TestWorktreeBranchesRefusesAFolderOutsideTheProjectWhateverItIs(t *testing.T) {
	workspace, st := branchesFixture(t)
	if err := os.MkdirAll(filepath.Join(workspace, "plain"), 0o755); err != nil {
		t.Fatal(err)
	}
	other := filepath.Join(workspace, "other")
	gitIn(t.Context(), t, workspace, "init", "-q", "-b", "feature", other)
	commitFrame(t, other, "v2\n")
	if err := st.AddProject(state.Project{Name: "work", Repos: []string{"work"}}); err != nil {
		t.Fatal(err)
	}
	reg := branchesRegistry(t, st)
	for _, repo := range []string{"plain", "other"} {
		_, err := runBranches(t, reg, "--project=work", "--repo="+repo, "--json")
		if !errors.Is(err, manager.ErrRepoNotInProject) {
			t.Fatalf("repo %s: err = %v, want the folder refused as outside the project before any git check", repo, err)
		}
	}
}

func TestWorktreeBranchesRefusesARepoOutsideTheProject(t *testing.T) {
	workspace, st := branchesFixture(t)
	other := filepath.Join(workspace, "other")
	gitIn(t.Context(), t, workspace, "init", "-q", "-b", "feature", other)
	commitFrame(t, other, "v2\n")
	if err := st.AddProject(state.Project{Name: "work", Repos: []string{"work"}}); err != nil {
		t.Fatal(err)
	}

	_, err := runBranches(t, branchesRegistry(t, st), "--project=work", "--repo=other", "--json")
	if !errors.Is(err, manager.ErrRepoNotInProject) {
		t.Fatalf("err = %v, want the repository refused as outside the project", err)
	}
}

func TestWorktreeBranchesRefusesARepoOutsideTheWorktreeRoot(t *testing.T) {
	base := t.TempDir()
	outside := filepath.Join(base, "outside")
	gitIn(t.Context(), t, base, "init", "-q", "-b", "main", outside)
	commitFrame(t, outside, "v1\n")
	workspace := filepath.Join(base, "ws")
	if err := os.MkdirAll(workspace, 0o755); err != nil {
		t.Fatal(err)
	}
	st, err := state.LoadState(filepath.Join(t.TempDir(), "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := st.SetWorkspace(workspace); err != nil {
		t.Fatal(err)
	}
	reg := branchesRegistry(t, st)

	for _, repo := range []string{"../outside", outside} {
		if out, err := runBranches(t, reg, "--project=work", "--repo="+repo, "--json"); err == nil {
			t.Fatalf("repo %q outside the workspace root accepted: %s", repo, out)
		}
	}
}

func TestWorktreeBranchesRefusesARepoThatIsNotAWorkspaceRepository(t *testing.T) {
	workspace, st := branchesFixture(t)
	plain := filepath.Join(workspace, "plain")
	if err := os.MkdirAll(plain, 0o755); err != nil {
		t.Fatal(err)
	}
	reg := branchesRegistry(t, st)
	for _, repo := range []string{"plain", "../work", "ghost"} {
		if out, err := runBranches(t, reg, "--project=work", "--repo="+repo, "--json"); err == nil {
			t.Fatalf("repo %q accepted: %s", repo, out)
		}
	}
}
