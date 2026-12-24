package state

import (
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/projects"
)

func TestProjectGovernedFollowsItsMembers(t *testing.T) {
	st := newGovernedProjectState(t)
	if err := st.AddProject(projects.Project{Name: "personal", Repos: []string{"personal"}}); err != nil {
		t.Fatal(err)
	}
	if !st.ProjectGoverned("herrscher") {
		t.Fatal("project with a member reported ungoverned")
	}
	if st.ProjectGoverned("personal") {
		t.Fatal("project without members reported governed")
	}
	if st.ProjectGoverned("missing") {
		t.Fatal("unknown project reported governed")
	}
}
