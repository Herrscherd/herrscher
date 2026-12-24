package manager

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/projects"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/internal/atomicfile"
)

var errSessionWrite = errors.New("disk full while saving the session")

func projectFixture(t *testing.T, workspace string) (*Handler, *fakeWT, *state.State) {
	t.Helper()
	h, _, _, wt, _, st := newTestHandler(t, "")
	if err := st.SetHome(state.HomeRef{ID: "cat1", Type: "category"}); err != nil {
		t.Fatal(err)
	}
	if err := st.SetWorkspace(workspace); err != nil {
		t.Fatal(err)
	}
	return h, wt, st
}

func addProjectFixture(t *testing.T, st *state.State, name string, repos ...string) {
	t.Helper()
	if err := st.AddProject(projects.Project{Name: name, Repos: repos}); err != nil {
		t.Fatal(err)
	}
}

type resolveRepoCase struct {
	name        string
	project     string
	repo        string
	repos       []string
	wantRepo    string
	wantErr     error
	wantInvalid bool
}

func TestSessionCreateResolvesRepo(t *testing.T) {
	tests := []resolveRepoCase{
		{name: "one repo", project: "shop", repos: []string{"api"}, wantRepo: "api"},
		{name: "several repos, one chosen", project: "shop", repo: "web", repos: []string{"api", "web"}, wantRepo: "web"},
		{name: "several repos, none chosen", project: "shop", repos: []string{"api", "web"}, wantErr: projects.ErrRepoAmbiguous},
		{name: "repo outside the project", project: "shop", repo: "ghost", repos: []string{"api"}, wantErr: ErrRepoNotInProject},
		{name: "known project without repository refused", project: "empty", repos: []string{}, wantErr: projects.ErrNoRepo},
		{name: "repo without project refused", repo: "api", wantInvalid: true},
		{name: "unknown project registers a mono-repo", project: "fresh", wantRepo: "fresh"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			checkResolveRepo(t, tt)
		})
	}
}

func checkResolveRepo(t *testing.T, tt resolveRepoCase) {
	t.Helper()
	h, wt, st := projectFixture(t, "/ws")
	if tt.repos != nil {
		addProjectFixture(t, st, tt.project, tt.repos...)
	}
	input := args("name", "demo", "project", tt.project)
	if tt.repo != "" {
		input = args("name", "demo", "project", tt.project, "repo", tt.repo)
	}
	_, err := h.sessionCreateRun(localCtx(), input)
	switch {
	case tt.wantInvalid:
		if _, invalid := errors.AsType[*cli.InvalidValueError](err); !invalid {
			t.Fatalf("err = %v, want cli.InvalidValueError", err)
		}
		assertNoSession(t, st)
	case tt.wantErr != nil:
		assertRefusedCreate(t, st, err, tt.wantErr)
	default:
		assertCreatedIn(t, st, wt, err, tt.project, tt.wantRepo)
	}
}

func assertRefusedCreate(t *testing.T, st *state.State, err, want error) {
	t.Helper()
	if !errors.Is(err, want) {
		t.Fatalf("err = %v, want %v", err, want)
	}
	assertNoSession(t, st)
}

func assertNoSession(t *testing.T, st *state.State) {
	t.Helper()
	if _, exists := st.FindSession("demo"); exists {
		t.Fatal("a refused repo must not create the session")
	}
}

func TestSessionCreateRefusesAProjectWithoutRepositoryWithItsRemedy(t *testing.T) {
	h, wt, st := projectFixture(t, "/ws")
	addProjectFixture(t, st, "bare")
	_, err := h.sessionCreateRun(localCtx(), args("name", "demo", "project", "bare"))
	if !errors.Is(err, projects.ErrNoRepo) {
		t.Fatalf("err = %v, want projects.ErrNoRepo", err)
	}
	if !strings.Contains(err.Error(), "project repo-add") {
		t.Fatalf("err = %v, want the project repo-add remedy", err)
	}
	if shown := cli.Localize(clitext.NewMessages(), err, i18n.French).Error(); !strings.Contains(shown, "project repo-add bare") {
		t.Fatalf("the refusal must cite the repo-add command of the project, got %q", shown)
	}
	if len(wt.createdRepos) != 0 {
		t.Fatalf("a refused project must not create a worktree, created %+v", wt.createdRepos)
	}
	if project, _ := st.FindProject("bare"); len(project.Repos) != 0 {
		t.Fatalf("refused project gained repos %v", project.Repos)
	}
}

func TestSessionCreateRegistersAnUnknownProjectOnlyOnceTheSessionIsSaved(t *testing.T) {
	h, _, _ := projectFixture(t, "/ws")
	path := filepath.Join(t.TempDir(), "state.json")
	st := state.NewStateWith(path, func(name string, data []byte, perm os.FileMode) error {
		if bytes.Contains(data, []byte(`"demo"`)) {
			return errSessionWrite
		}
		return atomicfile.Write(name, data, perm)
	})
	st.InstanceID = testInstance
	if err := st.SetHome(state.HomeRef{ID: "cat1", Type: "category"}); err != nil {
		t.Fatal(err)
	}
	if err := st.SetWorkspace("/ws"); err != nil {
		t.Fatal(err)
	}
	h.st = st

	_, err := h.sessionCreateRun(localCtx(), args("name", "demo", "project", "fresh"))
	if !errors.Is(err, errSessionWrite) {
		t.Fatalf("err = %v, want the session save failure", err)
	}
	if _, registered := st.FindProject("fresh"); registered {
		t.Fatal("the unknown project was registered although the session was never saved")
	}
	if _, exists := st.FindSession("demo"); exists {
		t.Fatal("the session is in memory although its save failed")
	}
}

func assertCreatedIn(t *testing.T, st *state.State, wt *fakeWT, err error, project, repo string) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
	if len(wt.createdRepos) != 1 || wt.createdRepos[0] != "/ws/"+repo {
		t.Fatalf("worktree created in %+v, want /ws/%s", wt.createdRepos, repo)
	}
	sess, _ := st.FindSession("demo")
	if sess.RepoName() != repo {
		t.Fatalf("session repo = %q, want %q", sess.RepoName(), repo)
	}
	if _, registered := st.FindProject(project); !registered {
		t.Fatalf("project %q not registered after create", project)
	}
}

func TestSessionCloseAfterReattribution(t *testing.T) {
	h, wt, st := projectFixture(t, "/ws")
	addProjectFixture(t, st, "shop", "api")
	addProjectFixture(t, st, "lib", "api", "web")
	if _, err := h.sessionCreateRun(localCtx(), args("name", "demo", "project", "shop")); err != nil {
		t.Fatal(err)
	}
	if _, err := h.sessionSetProjectRun(localCtx(), args("name", "demo", "project", "lib")); err != nil {
		t.Fatal(err)
	}
	sess, _ := st.FindSession("demo")
	if sess.Project != "lib" || sess.RepoName() != "api" {
		t.Fatalf("after reattribution project=%q repo=%q, want lib/api", sess.Project, sess.RepoName())
	}
	if _, err := h.sessionCloseRun(localCtx(), args("name", "demo")); err != nil {
		t.Fatal(err)
	}
	if len(wt.removed) != 1 {
		t.Fatalf("close must remove the worktree once, removed %+v", wt.removed)
	}
}

func TestSessionSetProjectRefusesRepoOutsideTarget(t *testing.T) {
	h, _, st := projectFixture(t, "/ws")
	addProjectFixture(t, st, "shop", "api")
	addProjectFixture(t, st, "other", "web")
	addProjectFixture(t, st, "bare")
	if _, err := h.sessionCreateRun(localCtx(), args("name", "demo", "project", "shop")); err != nil {
		t.Fatal(err)
	}
	_, err := h.sessionSetProjectRun(localCtx(), args("name", "demo", "project", "other"))
	if !errors.Is(err, ErrRepoNotInProject) {
		t.Fatalf("err = %v, want ErrRepoNotInProject", err)
	}
	sess, _ := st.FindSession("demo")
	if sess.Project != "shop" || sess.RepoName() != "api" {
		t.Fatalf("a refused move must change nothing, got project=%q repo=%q", sess.Project, sess.RepoName())
	}
	_, err = h.sessionSetProjectRun(localCtx(), args("name", "demo", "project", "ghost"))
	var notFound *projects.NotFoundError
	if !errors.As(err, &notFound) {
		t.Fatalf("unknown target project: err = %v, want projects.NotFoundError", err)
	}
	_, err = h.sessionSetProjectRun(localCtx(), args("name", "demo", "project", "bare"))
	if !errors.Is(err, projects.ErrNoRepo) {
		t.Fatalf("target without repository: err = %v, want projects.ErrNoRepo", err)
	}
}

func TestSessionSetProjectRefusesAProjectOffTheHostList(t *testing.T) {
	h, _, st := projectFixture(t, "/ws")
	addProjectFixture(t, st, "shop", "api")
	addProjectFixture(t, st, "lib", "api")
	if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "demo", Host: "box", Project: "shop", Repo: "api", ChannelID: "1"}, nil); err != nil {
		t.Fatal(err)
	}
	ctx := localCtx()

	h.SetHosts(&projectGate{fakeHosts: &fakeHosts{name: "box"}, t: t, allowed: "shop"})
	if _, err := h.sessionSetProjectRun(ctx, args("name", "demo", "project", "lib")); !errors.Is(err, errProjectRefused) {
		t.Fatalf("a target the host does not take: err = %v, want the host refusal", err)
	}
	if sess, _ := st.FindSession("demo"); sess.Project != "shop" {
		t.Fatalf("a refused move changed the project to %q", sess.Project)
	}

	h.SetHosts(&projectGate{fakeHosts: &fakeHosts{name: "box"}, t: t, allowed: "lib"})
	if _, err := h.sessionSetProjectRun(ctx, args("name", "demo", "project", "lib")); err != nil {
		t.Fatalf("a target the host takes: %v", err)
	}
	if sess, _ := st.FindSession("demo"); sess.Project != "lib" {
		t.Fatalf("project = %q after an allowed move, want lib", sess.Project)
	}
}

func TestProjectVerbs(t *testing.T) {
	workspace := t.TempDir()
	if err := os.Mkdir(filepath.Join(workspace, "api"), 0o755); err != nil {
		t.Fatal(err)
	}
	h, _, st := projectFixture(t, workspace)
	ctx := localCtx()

	assertProjectCreateAndRepoAdd(ctx, t, h, st)
	assertProjectReads(ctx, t, h)
	assertUnknownProjectVerbs(ctx, t, h)

	if _, err := h.projectRepoRemoveRun(ctx, args("project", "shop", "repo", "web")); !errors.Is(err, ErrRepoNotInProject) {
		t.Fatalf("remove of a repo outside the project: err = %v, want ErrRepoNotInProject", err)
	}
	if _, err := h.projectRepoRemoveRun(ctx, args("project", "shop", "repo", "api")); err != nil {
		t.Fatal(err)
	}
	project, _ := st.FindProject("shop")
	if len(project.Repos) != 0 {
		t.Fatalf("repos after remove = %v, want none", project.Repos)
	}
}

func assertProjectCreateAndRepoAdd(ctx context.Context, t *testing.T, h *Handler, st *state.State) {
	t.Helper()
	if _, err := h.projectCreateRun(ctx, args("name", "shop")); err != nil {
		t.Fatal(err)
	}
	var exists *projects.ExistsError
	if _, err := h.projectCreateRun(ctx, args("name", "shop")); !errors.As(err, &exists) {
		t.Fatalf("second create: err = %v, want projects.ExistsError", err)
	}
	if _, err := h.projectCreateRun(ctx, args("name", "bad/name")); err == nil {
		t.Fatal("an invalid project name must be refused")
	}

	var missing *projects.RepoNotFoundError
	if _, err := h.projectRepoAddRun(ctx, args("project", "shop", "repo", "missing")); !errors.As(err, &missing) {
		t.Fatalf("repo add of a missing directory: err = %v, want projects.RepoNotFoundError", err)
	}
	if _, err := h.projectRepoAddRun(ctx, args("project", "shop", "repo", "api")); err != nil {
		t.Fatal(err)
	}
	if _, err := h.projectRepoAddRun(ctx, args("project", "shop", "repo", "api")); !errors.Is(err, projects.ErrRepoListed) {
		t.Fatalf("repo add twice: err = %v, want ErrRepoListed", err)
	}
	project, _ := st.FindProject("shop")
	if !slices.Equal(project.Repos, []string{"api"}) {
		t.Fatalf("repos = %v, want [api]", project.Repos)
	}
}

func assertProjectReads(ctx context.Context, t *testing.T, h *Handler) {
	t.Helper()
	if _, err := h.projectListRun(ctx, args()); err != nil {
		t.Fatal(err)
	}
	if _, err := h.projectShowRun(ctx, args("name", "shop")); err != nil {
		t.Fatal(err)
	}
}

func assertUnknownProjectVerbs(ctx context.Context, t *testing.T, h *Handler) {
	t.Helper()
	var notFound *projects.NotFoundError
	for name, run := range map[string]func() (contracts.Result, error){
		"show": func() (contracts.Result, error) { return h.projectShowRun(ctx, args("name", "ghost")) },
		"repo-add": func() (contracts.Result, error) {
			return h.projectRepoAddRun(ctx, args("project", "ghost", "repo", "api"))
		},
		"repo-remove": func() (contracts.Result, error) {
			return h.projectRepoRemoveRun(ctx, args("project", "ghost", "repo", "api"))
		},
	} {
		if _, err := run(); !errors.As(err, &notFound) || notFound.Name != "ghost" {
			t.Fatalf("%s of an unknown project: err = %v, want projects.NotFoundError naming ghost", name, err)
		}
	}
}
