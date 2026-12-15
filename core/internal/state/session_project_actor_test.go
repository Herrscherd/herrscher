package state

import (
	"errors"
	"testing"
)

func TestSetSessionProjectRefusesAPersonWithoutWriteOnTheTargetProject(t *testing.T) {
	st := newGovernedProjectState(t)
	must(t, st.AddProjectMember("herrscher", "bob", ProjectRoleWrite, PersonActor("alice"), orgNow()))
	must(t, st.AddProject(Project{Name: "shop", Repos: []string{"api"}}))
	must(t, st.AddProjectMember("shop", "alice", ProjectRoleAdmin, PersonActor("alice"), orgNow()))
	must(t, st.AddProjectMember("shop", "bob", ProjectRoleRead, PersonActor("alice"), orgNow()))
	must(t, st.AddSessionInSlot(Session{Name: "lead", Project: "herrscher", Repo: "herrscher", ChannelID: "1"}, nil))

	if _, err := st.SetSessionProject("lead", "shop", "api", PersonActor("bob")); !errors.Is(err, ErrProjectRole) {
		t.Fatalf("err = %v, want ErrProjectRole for a reader of the target", err)
	}
	if sess, _ := st.FindSession("lead"); sess.Project != "herrscher" {
		t.Fatalf("project = %q after a refused move, want herrscher", sess.Project)
	}
}

func TestSetSessionProjectRefusesAPersonWhoLostWriteOnTheSourceProject(t *testing.T) {
	st := newGovernedProjectState(t)
	must(t, st.AddProjectMember("herrscher", "bob", ProjectRoleRead, PersonActor("alice"), orgNow()))
	must(t, st.AddProject(Project{Name: "shop", Repos: []string{"api"}}))
	must(t, st.AddProjectMember("shop", "alice", ProjectRoleAdmin, PersonActor("alice"), orgNow()))
	must(t, st.AddProjectMember("shop", "bob", ProjectRoleWrite, PersonActor("alice"), orgNow()))
	must(t, st.AddSessionInSlot(Session{Name: "lead", Project: "herrscher", Repo: "herrscher", ChannelID: "1"}, nil))

	if _, err := st.SetSessionProject("lead", "shop", "api", PersonActor("bob")); !errors.Is(err, ErrProjectRole) {
		t.Fatalf("err = %v, want ErrProjectRole for a reader of the session's project", err)
	}
	if sess, _ := st.FindSession("lead"); sess.Project != "herrscher" {
		t.Fatalf("project = %q after a refused move, want herrscher", sess.Project)
	}
}

func TestSetSessionProjectRefusesAStrangerToAGovernedProject(t *testing.T) {
	st := newGovernedProjectState(t)
	must(t, st.AddProject(Project{Name: "shop", Repos: []string{"api"}}))
	must(t, st.AddProjectMember("shop", "alice", ProjectRoleAdmin, PersonActor("alice"), orgNow()))
	must(t, st.AddSessionInSlot(Session{Name: "lead", Project: "herrscher", Repo: "herrscher", ChannelID: "1"}, nil))

	if _, err := st.SetSessionProject("lead", "shop", "api", PersonActor("mallory")); !errors.Is(err, ErrProjectNotMember) {
		t.Fatalf("err = %v, want ErrProjectNotMember", err)
	}
}
