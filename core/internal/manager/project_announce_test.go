package manager

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/internal/projects"
	"github.com/Herrscherd/herrscher/core/internal/session/home"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/internal/atomicfile"
)

type projectChangeRecorder struct {
	sessions []string
	projects []string
	notices  []contracts.Notice
}

func (r *projectChangeRecorder) ProjectChanged(session, project string, notice contracts.Notice) {
	r.sessions = append(r.sessions, session)
	r.projects = append(r.projects, project)
	r.notices = append(r.notices, notice)
}

func announcedProjectFixture(t *testing.T) (*Handler, *state.State, *projectChangeRecorder, *bool) {
	t.Helper()
	h, _, _ := projectFixture(t, "/ws")
	failing := new(bool)
	path := filepath.Join(t.TempDir(), "state.json")
	st := state.NewStateWith(path, func(name string, data []byte, perm os.FileMode) error {
		if *failing {
			return errSessionWrite
		}
		return atomicfile.Write(name, data, perm)
	})
	st.InstanceID = testInstance
	if err := st.SetHome(home.Ref{ID: "cat1", Type: "category"}); err != nil {
		t.Fatal(err)
	}
	if err := st.SetWorkspace("/ws"); err != nil {
		t.Fatal(err)
	}
	h.st = st
	h.places = placesOver(h, hostsOf(t, h), &fakeForge{})
	addProjectFixture(t, st, "shop", "api")
	addProjectFixture(t, st, "lib", "api")
	addProjectFixture(t, st, "other", "web")
	rec := &projectChangeRecorder{}
	h.SetProjectChanges(rec)
	if _, err := h.sessionCreateRun(localCtx(), args("name", "demo", "project", "shop")); err != nil {
		t.Fatal(err)
	}
	return h, st, rec, failing
}

func TestSessionSetProjectAnnouncesTheChangeOnceAfterTheSave(t *testing.T) {
	h, st, rec, _ := announcedProjectFixture(t)
	if _, err := h.sessionSetProjectRun(localCtx(), args("name", "demo", "project", "lib")); err != nil {
		t.Fatal(err)
	}
	if len(rec.projects) != 1 || rec.sessions[0] != "demo" || rec.projects[0] != "lib" {
		t.Fatalf("announced sessions %v projects %v, want one change of demo to lib", rec.sessions, rec.projects)
	}
	if rec.notices[0].Code != contracts.CodeSessionProjectSet {
		t.Fatalf("notice code = %v, want CodeSessionProjectSet", rec.notices[0].Code)
	}
	text, err := contracts.NewRenderer().Render(i18n.English, rec.notices[0])
	if err != nil || text != "session demo is now in project lib" {
		t.Fatalf("notice = %q, %v, want the session and its new project", text, err)
	}
	if sess, _ := st.FindSession("demo"); sess.Project != "lib" {
		t.Fatalf("project = %q after the move, want lib", sess.Project)
	}
}

func TestSessionSetProjectAnnouncesNothingWhenTheProjectStaysTheSame(t *testing.T) {
	h, _, rec, _ := announcedProjectFixture(t)
	if _, err := h.sessionSetProjectRun(localCtx(), args("name", "demo", "project", "shop")); err != nil {
		t.Fatal(err)
	}
	if len(rec.projects) != 0 {
		t.Fatalf("announced %v for an unchanged project, want nothing", rec.projects)
	}
}

func TestSessionSetProjectAnnouncesNothingWhenTheMoveIsRefused(t *testing.T) {
	h, st, rec, _ := announcedProjectFixture(t)
	_, err := h.sessionSetProjectRun(localCtx(), args("name", "demo", "project", "other"))
	if !errors.Is(err, projects.ErrRepoNotInProject) {
		t.Fatalf("err = %v, want projects.ErrRepoNotInProject", err)
	}
	if len(rec.projects) != 0 {
		t.Fatalf("announced %v for a refused move, want nothing", rec.projects)
	}
	if sess, _ := st.FindSession("demo"); sess.Project != "shop" {
		t.Fatalf("project = %q after a refused move, want shop", sess.Project)
	}
}

func TestSessionSetProjectAnnouncesNothingWhenTheSaveFails(t *testing.T) {
	h, st, rec, failing := announcedProjectFixture(t)
	*failing = true
	if _, err := h.sessionSetProjectRun(localCtx(), args("name", "demo", "project", "lib")); err == nil {
		t.Fatal("set-project succeeded although its save failed")
	}
	if len(rec.projects) != 0 {
		t.Fatalf("announced %v although the save failed, want nothing", rec.projects)
	}
	if sess, _ := st.FindSession("demo"); sess.Project != "shop" {
		t.Fatalf("project = %q after a failed save, want shop", sess.Project)
	}
}
