package worktreecmd_test

import (
	"encoding/json"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/gitenv/gitenvtest"
	"github.com/Herrscherd/herrscher/core/internal/worktree"
	"github.com/Herrscherd/herrscher/core/internal/worktree/worktreecmd"
)

const fixtureInstance = "ab12"

type singleRepository struct {
	root      string
	occupants []worktree.Occupant
}

func (s singleRepository) Root() string { return s.root }

func (s singleRepository) Folder(name string) (string, bool) {
	return filepath.Join(s.root, name), name == "work" || name == "other"
}

func (singleRepository) CheckRepository(string, string) error { return nil }

func (singleRepository) Projects() []worktree.Project { return []worktree.Project{{Name: "work"}} }

func (s singleRepository) Occupants() []worktree.Occupant { return s.occupants }

func newSingleRepository(t *testing.T) singleRepository {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	workspace := singleRepository{root: root}
	gitenvtest.Git(t, root, "init", "-q", "-b", "main", workspace.repo())
	gitenvtest.Git(t, workspace.repo(), "-c", "user.name=fixture", "-c", "user.email=fixture@example.invalid", "commit", "-q", "--allow-empty", "-m", "first")
	return workspace
}

func (s singleRepository) repo() string { return filepath.Join(s.root, "work") }

func (s singleRepository) sessionPath(name string) string {
	return filepath.Join(s.repo(), ".herrscher-sessions", fixtureInstance, name)
}

func registryOver(t *testing.T, workspaces worktree.Workspaces) *cli.Registry {
	t.Helper()
	messages := clitext.NewMessages()
	inventory := worktree.NewInventory(worktree.InventoryNeeds{
		Workspaces: workspaces,
		Checkouts:  worktree.NewWorktreer(messages, fixtureInstance),
		Log:        slog.New(slog.DiscardHandler),
	})
	node, err := worktreecmd.Family(inventory, messages, func() i18n.Language { return i18n.English })
	if err != nil {
		t.Fatal(err)
	}
	registry := cli.NewRegistry(messages)
	if err := registry.MountNative(node); err != nil {
		t.Fatal(err)
	}
	return registry
}

func run(t *testing.T, registry *cli.Registry, line string) (string, error) {
	t.Helper()
	result, err := registry.Dispatch(t.Context(), append([]string{worktreecmd.FamilyName}, strings.Fields(line)...))
	if err != nil {
		return "", err
	}
	return cli.Render(clitext.NewMessages(), result, nil, true, i18n.English)
}

func answer(t *testing.T, registry *cli.Registry, line string) map[string]any {
	t.Helper()
	out, err := run(t, registry, line)
	if err != nil {
		t.Fatalf("worktree %s: %v", line, err)
	}
	var view map[string]any
	if err := json.Unmarshal([]byte(out), &view); err != nil {
		t.Fatalf("worktree %s answered no JSON object: %v\n%s", line, err, out)
	}
	return view
}

func requireAnswer(t *testing.T, got any, want string) {
	t.Helper()
	encoded, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	if string(encoded) != want {
		t.Fatalf("answered\n%s\nwant\n%s", encoded, want)
	}
}

func TestListAnswersEveryFieldOfAWorktree(t *testing.T) {
	workspace := newSingleRepository(t)
	missing, free := workspace.sessionPath("gone"), workspace.sessionPath("free")
	gitenvtest.Git(t, workspace.repo(), "worktree", "add", "-q", "-b", "feat", free)
	workspace.occupants = []worktree.Occupant{{Session: "gone", Path: missing}}

	worktrees, ok := answer(t, registryOver(t, workspace), "list")["worktrees"].([]any)
	if !ok || len(worktrees) != 2 {
		t.Fatalf("worktrees = %v, want the free one and the missing one", worktrees)
	}
	readable, ok := worktrees[0].(map[string]any)
	if !ok || readable["size"] == nil || readable["freeSince"] == nil {
		t.Fatalf("readable = %v, want its size and the time it was left at", worktrees[0])
	}
	delete(readable, "size")
	delete(readable, "freeSince")
	head := gitenvtest.Git(t, free, "rev-parse", "HEAD")
	requireAnswer(t, readable, `{"ahead":0,"base":"main","baseStale":false,"behind":0,"branch":"feat","broken":false,"dirty":false,"head":"`+head+`","merged":true,"missing":false,"path":"`+free+`","repo":"`+workspace.repo()+`","session":null,"sizeComplete":true}`)
	requireAnswer(t, worktrees[1], `{"ahead":null,"base":"","baseStale":false,"behind":null,"branch":"","broken":false,"dirty":false,"freeSince":null,"head":"","merged":null,"missing":true,"path":"`+missing+`","repo":"`+workspace.repo()+`","session":"gone","size":null,"sizeComplete":null}`)
}

func TestListAnswersAnEmptyArrayWithoutWorktrees(t *testing.T) {
	requireAnswer(t, answer(t, registryOver(t, newSingleRepository(t)), "list"), `{"worktrees":[]}`)
}

func TestBranchesAnswersEveryFieldAndEmptyArrays(t *testing.T) {
	workspace := newSingleRepository(t)
	gitenvtest.Git(t, workspace.repo(), "checkout", "-q", "--detach")
	registry := registryOver(t, workspace)
	commit := gitenvtest.Git(t, workspace.repo(), "log", "-1", "--format=%ct", "main")

	out, err := run(t, registry, "branches --project=work")
	if err != nil {
		t.Fatal(err)
	}
	want := `{"project":"work","repo":"work","current":"","default":"main","checkedOut":[],"local":[{"name":"main","lastCommit":` + commit + `,"checkedOut":false,"session":null,"ahead":0,"behind":0,"merged":true}],"localTruncated":false,"remote":[],"remoteTruncated":false,"acceptsBranchName":true}`
	if strings.TrimSpace(out) != want {
		t.Fatalf("answered\n%s\nwant\n%s", out, want)
	}
}

func TestBranchesAnswersNoDistanceWithoutADefaultBranch(t *testing.T) {
	workspace := newSingleRepository(t)
	gitenvtest.Git(t, workspace.repo(), "branch", "-m", "main", "trunk")
	commit := gitenvtest.Git(t, workspace.repo(), "log", "-1", "--format=%ct", "trunk")

	view := answer(t, registryOver(t, workspace), "branches --project=work")
	requireAnswer(t, view["local"], `[{"ahead":null,"behind":null,"checkedOut":true,"lastCommit":`+commit+`,"merged":null,"name":"trunk","session":null}]`)
}

func TestBranchesAnswersTheDateOfTheLastFetch(t *testing.T) {
	workspace := newSingleRepository(t)
	fetched := time.Date(2026, time.December, 24, 10, 0, 0, 0, time.UTC)
	fetchHead := filepath.Join(workspace.repo(), ".git", "FETCH_HEAD")
	if err := os.WriteFile(fetchHead, []byte{}, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(fetchHead, fetched, fetched); err != nil {
		t.Fatal(err)
	}
	registry := registryOver(t, workspace)

	out, err := run(t, registry, "branches --project=work")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, `"fetchedAt":"2026-12-24T10:00:00Z"`) {
		t.Fatalf("branches do not answer the fetch date: %s", out)
	}
}

func TestBranchesAnswersTheLastFetchMadeFromAnyWorktree(t *testing.T) {
	workspace := newSingleRepository(t)
	older := time.Date(2026, time.December, 24, 10, 0, 0, 0, time.UTC)
	newer := time.Date(2026, time.December, 25, 9, 30, 0, 0, time.UTC)
	mainFetchHead := filepath.Join(workspace.repo(), ".git", "FETCH_HEAD")
	if err := os.WriteFile(mainFetchHead, []byte{}, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(mainFetchHead, older, older); err != nil {
		t.Fatal(err)
	}
	gitenvtest.Git(t, workspace.repo(), "worktree", "add", "-q", "-b", "linked", filepath.Join(workspace.root, "linked"))
	linkedFetchHead := filepath.Join(workspace.repo(), ".git", "worktrees", "linked", "FETCH_HEAD")
	if err := os.WriteFile(linkedFetchHead, []byte{}, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(linkedFetchHead, newer, newer); err != nil {
		t.Fatal(err)
	}

	out, err := run(t, registryOver(t, workspace), "branches --project=work")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, `"fetchedAt":"2026-12-25T09:30:00Z"`) {
		t.Fatalf("branches answer the main fetch, not the newer fetch of a linked worktree: %s", out)
	}
}

func TestBranchesReadsTheRepositoryItIsGiven(t *testing.T) {
	workspace := newSingleRepository(t)
	gitenvtest.Git(t, workspace.root, "clone", "-q", workspace.repo(), filepath.Join(workspace.root, "other"))
	gitenvtest.Git(t, filepath.Join(workspace.root, "other"), "checkout", "-q", "-b", "feature")

	view := answer(t, registryOver(t, workspace), "branches --project=work --repo=other")
	if view["project"] != "work" || view["repo"] != "other" || view["current"] != "feature" {
		t.Fatalf("view = %v, want the branches of other", view)
	}
}

func TestAttachThenDeleteBranchAnswerWhatTheyDid(t *testing.T) {
	workspace := newSingleRepository(t)
	gitenvtest.Git(t, workspace.repo(), "branch", "feat")
	gitenvtest.Git(t, workspace.repo(), "branch", "merged")
	registry := registryOver(t, workspace)

	requireAnswer(t, answer(t, registry, "attach --project=work --branch=feat"), `{"branch":"feat","path":"`+workspace.sessionPath("feat")+`"}`)
	requireAnswer(t, answer(t, registry, "delete-branch --project=work --branch=merged"), `{"branch":"merged","deleted":true}`)
}

func TestDeleteAnswersThePathItRemovedAndKeepsTheBranch(t *testing.T) {
	workspace := newSingleRepository(t)
	gitenvtest.Git(t, workspace.repo(), "branch", "feat")
	registry := registryOver(t, workspace)
	path, ok := answer(t, registry, "attach --project=work --branch=feat")["path"].(string)
	if !ok {
		t.Fatal("attach did not answer the path of the worktree")
	}

	requireAnswer(t, answer(t, registry, "delete --path="+path), `{"deleted":true,"path":"`+path+`"}`)
	if !strings.Contains(gitenvtest.Git(t, workspace.repo(), "for-each-ref", "refs/heads/feat"), "feat") {
		t.Fatal("delete removed the branch of the worktree")
	}
}

func TestPruneMergedDeletesOnlyOnceTheFingerprintIsConfirmed(t *testing.T) {
	workspace := newSingleRepository(t)
	gitenvtest.Git(t, workspace.repo(), "branch", "merged")
	commit := gitenvtest.Git(t, workspace.repo(), "rev-parse", "merged")
	registry := registryOver(t, workspace)

	review := answer(t, registry, "prune-merged --project=work")
	fingerprint, ok := review["fingerprint"].(string)
	if !ok || fingerprint == "" {
		t.Fatalf("review = %v, want a fingerprint", review)
	}
	common := `"base":"main","candidates":[{"commit":"` + commit + `","name":"merged"}],`
	rest := `"fingerprint":"` + fingerprint + `","kept":[],"project":"work","repo":"work","truncated":false}`
	requireAnswer(t, review, `{`+common+`"deleted":[],`+rest)
	requireAnswer(t, answer(t, registry, "prune-merged --project=work --confirm="+fingerprint), `{`+common+`"deleted":["merged"],`+rest)
}

func TestACommandExplainsItsRefusal(t *testing.T) {
	registry := registryOver(t, newSingleRepository(t))
	for line, want := range map[string]string{
		"branches --project=ghost":                    "ghost",
		"attach --project=work --branch=ghost":        "branch ghost is not a local branch",
		"delete-branch --project=work --branch=ghost": "branch ghost is not a local branch",
		"prune-merged --project=work --confirm=0000":  "fingerprint",
		"delete --path=ghost":                         "ghost",
	} {
		if out, err := run(t, registry, line); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("worktree %s answered %q, %v, want a refusal saying %s", line, out, err, want)
		}
	}
}
