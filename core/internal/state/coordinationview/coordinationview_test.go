package coordinationview

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/gateway"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/gitenv"
	"github.com/Herrscherd/herrscher/core/gitenv/gitenvtest"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/session/coordination"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/worktree"
)

type recordedSessions []state.Session

func (r recordedSessions) SnapshotSessions() []state.Session { return r }

type openedWorker struct {
	by            string
	spec          gateway.CreateSession
	vendor, model string
}

func (o *openedWorker) CreateCoordinated(ctx context.Context, spec gateway.CreateSession, vendor, model string) (contracts.Result, error) {
	*o = openedWorker{by: authz.PrincipalFrom(ctx).ID, spec: spec, vendor: vendor, model: model}
	return contracts.Result{}, nil
}

func (*openedWorker) Close(context.Context, string, bool) (contracts.Result, error) {
	return contracts.Result{}, errors.New("nothing to close")
}

func TestTheLeadOfARecordedSessionSpeaksFrenchUnlessItChose(t *testing.T) {
	all := Sessions{Recorded: recordedSessions{{Name: "unset"}, {Name: "english", Language: "en"}}}.All()
	if all[0].Language != i18n.French || all[1].Language != i18n.English {
		t.Fatalf("languages = %v and %v, want French by default and the one chosen", all[0].Language, all[1].Language)
	}
}

func TestAWorkerIsOpenedWithItsVendorAndModelByTheOperatorWhenNobodyIsNamed(t *testing.T) {
	opened := &openedWorker{}
	worker := coordination.Worker{Name: "lead-scout", Project: "grove", Agent: "scout", Base: "session/lead", Parent: "lead", Vendor: "banyan", Model: "large"}
	if err := (Sessions{Lifecycle: opened}).Create(t.Context(), worker); err != nil {
		t.Fatal(err)
	}
	if opened.by != authz.LocalPrincipal {
		t.Fatalf("opened by %q, want the local operator", opened.by)
	}
	if opened.vendor != "banyan" || opened.model != "large" {
		t.Fatalf("opened on %q with %q, want the vendor and the model of the worker", opened.vendor, opened.model)
	}
	if spec := opened.spec; spec.Name != "lead-scout" || spec.Project != "grove" || spec.Agent != "scout" || spec.Base != "session/lead" || spec.Parent != "lead" {
		t.Fatalf("opened %+v, want what the worker asked for", spec)
	}
}

func TestAnAgentWhoseRolesCannotBeReadIsListedWithItsRefusal(t *testing.T) {
	store := agent.NewStore(t.TempDir())
	created, err := store.Create(agent.CreateSpec{Name: "scripter", Backend: "cedar"})
	if err != nil {
		t.Fatal(err)
	}
	if mkErr := os.Mkdir(filepath.Join(created.Home, "worker-models"), 0o755); mkErr != nil {
		t.Fatal(mkErr)
	}
	agents := Agents{Roster: store}
	listed, err := agents.List()
	if err != nil || len(listed) != 1 {
		t.Fatalf("list = %v, %v, want the one agent", listed, err)
	}
	got, found := agents.Get("scripter")
	if !found {
		t.Fatal("the agent is not found by its name")
	}
	for _, read := range []coordination.Agent{listed[0], got} {
		refused, ok := errors.AsType[*agent.RolesRefusedError](read.RolesErr)
		if !ok || refused.Agent != "scripter" || !errors.Is(refused, agent.ErrWorkerModelsIsDirectory) {
			t.Fatalf("roles refusal = %v, want the agent and why its file is not read", read.RolesErr)
		}
	}
	if _, absent := agents.Get("nobody"); absent {
		t.Fatal("an agent nobody created is found")
	}
}

func commit(t *testing.T, dir, file, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, file), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, argv := range [][]string{{"add", file}, {"commit", "-q", "-m", content}} {
		if out, err := gitenv.Command(t.Context(), append([]string{"-C", dir}, argv...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", argv, err, out)
		}
	}
}

func TestAMergeTellsHowItEnded(t *testing.T) {
	repo := gitenvtest.NewRepo(t, "main")
	trees := Worktrees{Worktreer: worktree.NewWorktreer(nil, "inst")}
	paths := make(map[string]string)
	for _, name := range []string{"lead", "worker"} {
		path, err := trees.Worktreer.Create(t.Context(), repo, name, "")
		if err != nil {
			t.Fatal(err)
		}
		paths[name] = path
	}
	branch, err := trees.SessionBranch(t.Context(), paths["worker"])
	if err != nil || branch != trees.Branch("worker") {
		t.Fatalf("branch = %q, %v, want the one of the session", branch, err)
	}
	merged := func(want coordination.MergeOutcome) coordination.Merge {
		t.Helper()
		merge, mergeErr := trees.Merge(t.Context(), paths["lead"], branch)
		if mergeErr != nil || merge.Outcome != want {
			t.Fatalf("merge = %+v, %v, want outcome %d", merge, mergeErr, want)
		}
		return merge
	}
	merged(coordination.MergeUpToDate)
	commit(t, paths["worker"], "notes.txt", "from the worker")
	merged(coordination.MergeApplied)
	commit(t, paths["worker"], "notes.txt", "again from the worker")
	commit(t, paths["lead"], "notes.txt", "from the lead")
	if merge := merged(coordination.MergeConflict); len(merge.Conflicts) != 1 || merge.Conflicts[0] != "notes.txt" {
		t.Fatalf("conflicts = %q, want notes.txt", merge.Conflicts)
	}
}
