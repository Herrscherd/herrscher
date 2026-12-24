package state

import (
	"errors"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/projects"
)

func TestAttachSessionProjectRefusesASessionThatAlreadyHasOne(t *testing.T) {
	st := newTestState(t)
	for _, p := range []projects.Project{{Name: "lib", Repos: []string{"api"}}, {Name: "shop", Repos: []string{"web"}}} {
		if err := st.AddProject(p); err != nil {
			t.Fatal(err)
		}
	}
	if err := st.AddSessionInSlot(Session{Name: "demo", Scratch: true}, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := st.AttachSessionProject("demo", "lib", "api", "/ws/api/demo", "main", authz.Actor{}); err != nil {
		t.Fatal(err)
	}
	_, err := st.AttachSessionProject("demo", "shop", "web", "/ws/web/demo", "main", authz.Actor{})
	if !errors.Is(err, ErrSessionHasProject) {
		t.Fatalf("err = %v, want ErrSessionHasProject", err)
	}
	var hasProject *SessionHasProjectError
	if !errors.As(err, &hasProject) || hasProject.Project != "lib" {
		t.Fatalf("err = %v, want the project lib named", err)
	}
	if sess, _ := st.FindSession("demo"); sess.Project != "lib" || sess.Worktree != "/ws/api/demo" {
		t.Fatalf("refused attach moved the session to project %q worktree %q", sess.Project, sess.Worktree)
	}
}
