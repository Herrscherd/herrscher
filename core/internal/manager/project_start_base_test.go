package manager

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/gitenv"
	"github.com/Herrscherd/herrscher/core/internal/projects"
	"github.com/Herrscherd/herrscher/core/internal/worktree"
	"github.com/Herrscherd/herrscher/core/internal/worktreerules"
)

const originSession = "alpha"

type originProject struct {
	h       *Handler
	wt      *worktree.Worktreer
	project string
	bare    string
	before  string
}

func originProjectHandler(t *testing.T, rules worktreerules.Rules) originProject {
	t.Helper()
	h, wt, project := projectRepoHandler(t)
	bare := filepath.Join(t.TempDir(), "origin.git")
	gitOutput(t, filepath.Dir(bare), "init", "-q", "--bare", "-b", "main", bare)
	gitOutput(t, project, "remote", "add", "origin", bare)
	gitOutput(t, project, "push", "-q", "origin", "HEAD:refs/heads/main")
	gitOutput(t, project, "remote", "set-head", "origin", "main")
	if err := h.st.AddProject(projects.Project{Name: "app", Repos: []string{"app"}, Worktree: rules}); err != nil {
		t.Fatal(err)
	}
	return originProject{h: h, wt: wt, project: project, bare: bare, before: revision(t, project, "HEAD")}
}

func (o originProject) advanceOrigin(t *testing.T) string {
	t.Helper()
	clone := filepath.Join(t.TempDir(), "clone")
	gitOutput(t, filepath.Dir(clone), "clone", "-q", o.bare, clone)
	gitOutput(t, clone, "config", "user.email", "t@example.com")
	gitOutput(t, clone, "config", "user.name", "t")
	gitOutput(t, clone, "commit", "-q", "--allow-empty", "-m", "next")
	gitOutput(t, clone, "push", "-q", "origin", "main")
	return revision(t, clone, "HEAD")
}

func (o originProject) create(t *testing.T, extra ...string) string {
	t.Helper()
	input := append([]string{"name", originSession, "project", "app"}, extra...)
	if _, err := o.h.sessionCreateRun(localCtx(), args(input...)); err != nil {
		t.Fatalf("create %s: %v", originSession, err)
	}
	return revision(t, o.wt.Path(o.project, originSession), "HEAD")
}

func revision(t *testing.T, dir, rev string) string {
	t.Helper()
	return strings.TrimSpace(gitOutput(t, dir, "rev-parse", rev))
}

func rulesWith(t *testing.T, update worktreerules.Update) worktreerules.Rules {
	t.Helper()
	rules, err := worktreerules.Rules{}.Updated(update)
	if err != nil {
		t.Fatal(err)
	}
	return rules
}

func TestASessionStartsFromTheFetchedDefaultBranchOfOrigin(t *testing.T) {
	o := originProjectHandler(t, worktreerules.Rules{})
	next := o.advanceOrigin(t)

	if head := o.create(t); head != next {
		t.Fatalf("worktree HEAD = %s, want the origin default %s", head, next)
	}
	branch := o.wt.Branch(originSession)
	if err := gitenv.Command(t.Context(), "-C", o.project, "config", "--get", "branch."+branch+".merge").Run(); err == nil {
		t.Fatal("the session branch tracks origin, a push would then target the default branch")
	}
}

func TestAnExplicitBaseWinsOverTheOriginRule(t *testing.T) {
	o := originProjectHandler(t, worktreerules.Rules{})
	o.advanceOrigin(t)

	if head := o.create(t, "base", o.before); head != o.before {
		t.Fatalf("worktree HEAD = %s, want the explicit base %s", head, o.before)
	}
}

func TestTheHeadBaseRuleFetchesNothing(t *testing.T) {
	o := originProjectHandler(t, rulesWith(t, worktreerules.Update{Base: stringOf(worktreerules.BaseHead)}))
	o.advanceOrigin(t)

	if head := o.create(t); head != o.before {
		t.Fatalf("worktree HEAD = %s, want the project HEAD %s", head, o.before)
	}
	if remote := revision(t, o.project, "origin/main"); remote != o.before {
		t.Fatalf("origin/main moved to %s, the head rule must not fetch", remote)
	}
}

func TestAFailedFetchStartsFromTheLastKnownBase(t *testing.T) {
	o := originProjectHandler(t, worktreerules.Rules{})
	o.advanceOrigin(t)
	gitOutput(t, o.project, "remote", "set-url", "origin", filepath.Join(t.TempDir(), "gone.git"))

	if head := o.create(t); head != o.before {
		t.Fatalf("worktree HEAD = %s, want the last known base %s", head, o.before)
	}
}

func stringOf(value string) *string {
	return &value
}
