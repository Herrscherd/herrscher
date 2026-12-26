package sessioncmd

import (
	"errors"
	"slices"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/projects"
	"github.com/Herrscherd/herrscher/core/internal/session/home"
	"github.com/Herrscherd/herrscher/core/internal/session/lifecycle"
	"github.com/Herrscherd/herrscher/core/internal/session/workplace"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

var errRestartRefused = errors.New("the supervisor refused the restart")

type homeFixture struct {
	h     *stage
	sup   *fakeSup
	wt    *fakeWT
	st    *state.State
	rec   *projectChangeRecorder
	reply string
}

func newHomeFixture(t *testing.T) homeFixture {
	t.Helper()
	h, _, sup, wt, _, st := newStage(t, "")
	if err := st.SetHome(home.Ref{ID: "cat1", Type: "category"}); err != nil {
		t.Fatal(err)
	}
	if err := st.SetWorkspace("/ws"); err != nil {
		t.Fatal(err)
	}
	addProjectFixture(t, st, "lib", "api")
	rec := &projectChangeRecorder{}
	h.projectChanged = rec.ProjectChanged
	res, err := h.needs().create(localCtx(), args("name", "demo"))
	if err != nil {
		t.Fatal(err)
	}
	reply := mustText(t, res)
	return homeFixture{h: h, sup: sup, wt: wt, st: st, rec: rec, reply: reply}
}

func TestSessionCreateWithoutProjectRunsInAScratchFolderNotARootCheckout(t *testing.T) {
	f := newHomeFixture(t)
	if len(f.wt.created) != 0 {
		t.Fatalf("a home session checked out %+v, want no worktree", f.wt.created)
	}
	sess, _ := f.st.FindSession("demo")
	if !sess.Scratch || sess.Project != "" || sess.Worktree != f.wt.ScratchPath("/ws", "demo") {
		t.Fatalf("home session = scratch %v project %q worktree %q, want a scratch folder without project", sess.Scratch, sess.Project, sess.Worktree)
	}
}

func TestSessionCreateWithoutProjectReplyNamesTheMissingProject(t *testing.T) {
	f := newHomeFixture(t)
	if !strings.Contains(f.reply, f.h.text(clitext.SessionNoProjectBanner, nil)) {
		t.Fatalf("reply %q does not announce the missing project", f.reply)
	}
}

func TestSessionOpenProjectAttachesTheHomeSessionToItsWorktree(t *testing.T) {
	f := newHomeFixture(t)
	if _, err := f.h.needs().openProject(localCtx(), args("name", "demo", "project", "lib")); err != nil {
		t.Fatal(err)
	}
	sess, _ := f.st.FindSession("demo")
	if sess.Project != "lib" || sess.RepoName() != "api" || sess.Scratch {
		t.Fatalf("attached session = project %q repo %q scratch %v, want lib/api without scratch", sess.Project, sess.RepoName(), sess.Scratch)
	}
	if sess.Worktree != f.wt.path || sess.Dir != f.wt.path {
		t.Fatalf("attached session worktree %q dir %q, want %q", sess.Worktree, sess.Dir, f.wt.path)
	}
	if !slices.Equal(f.wt.createdRepos, []string{"/ws/api"}) {
		t.Fatalf("worktree created in %v, want /ws/api", f.wt.createdRepos)
	}
	if !slices.Contains(f.wt.removedScrap, "demo") {
		t.Fatalf("home folder kept, removed scratch %v", f.wt.removedScrap)
	}
	if len(f.sup.restarted) == 0 || f.sup.restarted[len(f.sup.restarted)-1].Worktree != f.wt.path {
		t.Fatalf("agent restarted in %+v, want the new worktree", f.sup.restarted)
	}
	if len(f.rec.projects) == 0 || len(f.rec.notices) == 0 {
		t.Fatalf("attached session announced nothing: projects %v notices %v", f.rec.projects, f.rec.notices)
	}
	if f.rec.projects[len(f.rec.projects)-1] != "lib" || f.rec.notices[len(f.rec.notices)-1].Code != contracts.CodeSessionProjectSet {
		t.Fatalf("announced projects %v, want one change to lib", f.rec.projects)
	}
}

func TestSessionOpenProjectRefusesASessionThatAlreadyHasAProject(t *testing.T) {
	h, wt, st := projectFixture(t, "/ws")
	addProjectFixture(t, st, "shop", "api")
	addProjectFixture(t, st, "lib", "api")
	if _, err := h.needs().create(localCtx(), args("name", "demo", "project", "shop")); err != nil {
		t.Fatal(err)
	}
	created := len(wt.createdRepos)
	_, err := h.needs().openProject(localCtx(), args("name", "demo", "project", "lib"))
	if !errors.Is(err, lifecycle.ErrHasProject) {
		t.Fatalf("err = %v, want lifecycle.ErrHasProject", err)
	}
	if sess, _ := st.FindSession("demo"); sess.Project != "shop" || len(wt.createdRepos) != created {
		t.Fatalf("refused open-project moved the session to %q or created a worktree", sess.Project)
	}
}

func TestSessionOpenProjectRefusesAReadOnlyMember(t *testing.T) {
	h, st := governedShop(t)
	if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "alpha", Scratch: true}, nil); err != nil {
		t.Fatal(err)
	}
	_, err := h.needs().openProject(asPrincipal("chat:2"), args("name", "alpha", "project", "shop"))
	if _, notFound := errors.AsType[*projects.NotFoundError](err); !notFound {
		t.Fatalf("a read-only member must not open a project: got %v", err)
	}
	if sess, _ := st.FindSession("alpha"); sess.Project != "" || !sess.Scratch {
		t.Fatalf("refused open-project changed the session to project %q", sess.Project)
	}
}

func TestSessionOpenProjectRefusesAnAgentWhosePersonReadsTheProject(t *testing.T) {
	h, st := governedShop(t)
	if err := st.AddSessionInSlot(state.Session{Person: "lea", Name: "alpha", Scratch: true}, nil); err != nil {
		t.Fatal(err)
	}
	_, err := h.needs().openProject(asPrincipal(authz.SessionPrincipal("alpha").ID), args("name", "alpha", "project", "shop"))
	if _, notFound := errors.AsType[*projects.NotFoundError](err); !notFound {
		t.Fatalf("an agent must open a project with the role of its person, who only reads it: got %v", err)
	}
	if sess, _ := st.FindSession("alpha"); sess.Project != "" || !sess.Scratch {
		t.Fatalf("refused open-project by an agent changed the session to project %q", sess.Project)
	}
}

func TestSessionOpenProjectAnswersAMissingProjectLikeAForbiddenOne(t *testing.T) {
	h, st := governedShop(t)
	if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "alpha", Scratch: true}, nil); err != nil {
		t.Fatal(err)
	}
	_, forbidden := h.needs().openProject(asPrincipal(authz.SessionPrincipal("alpha").ID), args("name", "alpha", "project", "shop"))
	_, missing := h.needs().openProject(asPrincipal(authz.SessionPrincipal("alpha").ID), args("name", "alpha", "project", "nowhere"))
	if forbidden == nil || missing == nil {
		t.Fatalf("both attaches must be refused: forbidden=%v missing=%v", forbidden, missing)
	}
	if forbidden.Error() != (&projects.NotFoundError{Name: "shop"}).Error() || missing.Error() != (&projects.NotFoundError{Name: "nowhere"}).Error() {
		t.Fatalf("a project the agent cannot write answers %q and a missing one %q, want the same not-found answer", forbidden, missing)
	}
	if _, ok := errors.AsType[*projects.NotFoundError](forbidden); !ok {
		t.Fatalf("forbidden attach answered %T, want projects.NotFoundError", forbidden)
	}
	if sess, _ := st.FindSession("alpha"); sess.Project != "" || !sess.Scratch {
		t.Fatalf("refused open-project changed the session to project %q", sess.Project)
	}
}

func TestAttachSessionRefusesASessionThatJoinedAProjectMeanwhile(t *testing.T) {
	f := newHomeFixture(t)
	if _, err := f.h.needs().openProject(localCtx(), args("name", "demo", "project", "lib")); err != nil {
		t.Fatal(err)
	}
	_, err := f.h.attachSession(openProjectRequest{name: "demo", project: "lib"}, workplace.Placed{Project: "lib", Repository: "api", Folder: "/ws/api/other", Base: "main"})
	if !errors.Is(err, lifecycle.ErrHasProject) {
		t.Fatalf("err = %v, want lifecycle.ErrHasProject", err)
	}
	if sess, _ := f.st.FindSession("demo"); sess.Worktree != f.wt.path {
		t.Fatalf("a second attach moved the session to worktree %q", sess.Worktree)
	}
}

func TestSessionOpenProjectRestoresTheHomeSessionWhenTheRestartFails(t *testing.T) {
	f := newHomeFixture(t)
	f.sup.stopErrs = []error{errRestartRefused}
	_, err := f.h.needs().openProject(localCtx(), args("name", "demo", "project", "lib"))
	if !errors.Is(err, errRestartRefused) {
		t.Fatalf("err = %v, want the restart failure", err)
	}
	sess, _ := f.st.FindSession("demo")
	if sess.Project != "" || !sess.Scratch || sess.Worktree != f.wt.ScratchPath("/ws", "demo") {
		t.Fatalf("session after failed restart = project %q scratch %v worktree %q, want the home folder back", sess.Project, sess.Scratch, sess.Worktree)
	}
	if !slices.Contains(f.wt.removed, f.wt.path) {
		t.Fatalf("worktree %q not rolled back, removed %v", f.wt.path, f.wt.removed)
	}
	if len(f.rec.projects) != 0 {
		t.Fatalf("announced %v for a failed open-project, want nothing", f.rec.projects)
	}
}

func TestSessionOpenProjectLeavesTheHomeSessionWhenTheWorktreeFails(t *testing.T) {
	f := newHomeFixture(t)
	f.wt.checkoutErr = errRestartRefused
	if _, err := f.h.needs().openProject(localCtx(), args("name", "demo", "project", "lib")); err == nil {
		t.Fatal("open-project succeeded although the worktree could not be created")
	}
	sess, _ := f.st.FindSession("demo")
	if sess.Project != "" || !sess.Scratch {
		t.Fatalf("session = project %q scratch %v, want still a home session", sess.Project, sess.Scratch)
	}
	if len(f.sup.restarted) != 0 || len(f.rec.projects) != 0 {
		t.Fatalf("restarted %d times and announced %v, want neither", len(f.sup.restarted), f.rec.projects)
	}
}
