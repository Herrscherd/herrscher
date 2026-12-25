package state

import (
	"errors"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/projects"
)

func TestSetSessionProjectRefusesAPersonWithoutWriteOnTheTargetProject(t *testing.T) {
	st := newGovernedProjectState(t)
	must(t, st.AddProjectMember("herrscher", "bob", projects.RoleWrite, authz.PersonActor("alice"), orgNow()))
	must(t, st.AddProject(projects.Project{Name: "shop", Repos: []string{"api"}}))
	must(t, st.AddProjectMember("shop", "alice", projects.RoleAdmin, authz.PersonActor("alice"), orgNow()))
	must(t, st.AddProjectMember("shop", "bob", projects.RoleRead, authz.PersonActor("alice"), orgNow()))
	must(t, st.AddSessionInSlot(Session{Name: "lead", Project: "herrscher", Repo: "herrscher", ChannelID: "1"}, nil))

	if _, err := st.SetSessionProject("lead", "shop", "api", authz.PersonActor("bob")); !errors.Is(err, projects.ErrRole) {
		t.Fatalf("err = %v, want ErrRole for a reader of the target", err)
	}
	if sess, _ := st.FindSession("lead"); sess.Project != "herrscher" {
		t.Fatalf("project = %q after a refused move, want herrscher", sess.Project)
	}
}

func TestSetSessionProjectRefusesAPersonWhoLostWriteOnTheSourceProject(t *testing.T) {
	st := newGovernedProjectState(t)
	must(t, st.AddProjectMember("herrscher", "bob", projects.RoleRead, authz.PersonActor("alice"), orgNow()))
	must(t, st.AddProject(projects.Project{Name: "shop", Repos: []string{"api"}}))
	must(t, st.AddProjectMember("shop", "alice", projects.RoleAdmin, authz.PersonActor("alice"), orgNow()))
	must(t, st.AddProjectMember("shop", "bob", projects.RoleWrite, authz.PersonActor("alice"), orgNow()))
	must(t, st.AddSessionInSlot(Session{Name: "lead", Project: "herrscher", Repo: "herrscher", ChannelID: "1"}, nil))

	if _, err := st.SetSessionProject("lead", "shop", "api", authz.PersonActor("bob")); !errors.Is(err, projects.ErrRole) {
		t.Fatalf("err = %v, want ErrRole for a reader of the session's project", err)
	}
	if sess, _ := st.FindSession("lead"); sess.Project != "herrscher" {
		t.Fatalf("project = %q after a refused move, want herrscher", sess.Project)
	}
}

func TestSetSessionProjectRefusesAStrangerToAGovernedProject(t *testing.T) {
	st := newGovernedProjectState(t)
	must(t, st.AddProject(projects.Project{Name: "shop", Repos: []string{"api"}}))
	must(t, st.AddProjectMember("shop", "alice", projects.RoleAdmin, authz.PersonActor("alice"), orgNow()))
	must(t, st.AddSessionInSlot(Session{Name: "lead", Project: "herrscher", Repo: "herrscher", ChannelID: "1"}, nil))

	if _, err := st.SetSessionProject("lead", "shop", "api", authz.PersonActor("mallory")); !errors.Is(err, projects.ErrNotMember) {
		t.Fatalf("err = %v, want ErrNotMember", err)
	}
}
