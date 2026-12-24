package state

import (
	"errors"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/projects"
)

func TestAWriterCannotSetOrClearTheAbbreviationOfAGovernedProject(t *testing.T) {
	st := newGovernedProjectState(t)
	must(t, st.AddProjectMember("herrscher", "bob", projects.RoleWrite, authz.PersonActor("alice"), orgNow()))
	hr, err := projects.ParseAbbrev("HR")
	if err != nil {
		t.Fatal(err)
	}

	if err := st.SetProjectAbbrev("herrscher", hr, authz.PersonActor("bob"), orgNow()); !errors.Is(err, projects.ErrRole) {
		t.Fatalf("set by a writer = %v, want ErrRole", err)
	}
	if err := st.SetProjectAbbrev("herrscher", projects.Abbrev{}, authz.PersonActor("bob"), orgNow()); !errors.Is(err, projects.ErrRole) {
		t.Fatalf("clear by a writer = %v, want ErrRole", err)
	}
	if got := st.Projects[0].Abbrev.String(); got != "" {
		t.Fatalf("abbrev = %q after the refusals, want none", got)
	}
}

func TestAnAdminSetsAndClearsTheAbbreviationOfAGovernedProject(t *testing.T) {
	st := newGovernedProjectState(t)
	hr, err := projects.ParseAbbrev("hr")
	if err != nil {
		t.Fatal(err)
	}
	must(t, st.SetProjectAbbrev("herrscher", hr, authz.PersonActor("alice"), orgNow()))
	if got := st.Projects[0].Abbrev.String(); got != "HR" {
		t.Fatalf("abbrev = %q, want HR", got)
	}
	must(t, st.SetProjectAbbrev("herrscher", projects.Abbrev{}, authz.PersonActor("alice"), orgNow()))
	if got := st.Projects[0].Abbrev.String(); got != "" {
		t.Fatalf("abbrev = %q after clear, want none", got)
	}
}
