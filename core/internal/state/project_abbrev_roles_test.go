package state

import (
	"errors"
	"testing"
)

func TestAWriterCannotSetOrClearTheAbbreviationOfAGovernedProject(t *testing.T) {
	st := newGovernedProjectState(t)
	must(t, st.AddProjectMember("herrscher", "bob", ProjectRoleWrite, PersonActor("alice"), orgNow()))
	hr, err := ParseAbbrev("HR")
	if err != nil {
		t.Fatal(err)
	}

	if err := st.SetProjectAbbrev("herrscher", hr, PersonActor("bob"), orgNow()); !errors.Is(err, ErrProjectRole) {
		t.Fatalf("set by a writer = %v, want ErrProjectRole", err)
	}
	if err := st.SetProjectAbbrev("herrscher", Abbrev{}, PersonActor("bob"), orgNow()); !errors.Is(err, ErrProjectRole) {
		t.Fatalf("clear by a writer = %v, want ErrProjectRole", err)
	}
	if got := st.Projects[0].Abbrev.String(); got != "" {
		t.Fatalf("abbrev = %q after the refusals, want none", got)
	}
}

func TestAnAdminSetsAndClearsTheAbbreviationOfAGovernedProject(t *testing.T) {
	st := newGovernedProjectState(t)
	hr, err := ParseAbbrev("hr")
	if err != nil {
		t.Fatal(err)
	}
	must(t, st.SetProjectAbbrev("herrscher", hr, PersonActor("alice"), orgNow()))
	if got := st.Projects[0].Abbrev.String(); got != "HR" {
		t.Fatalf("abbrev = %q, want HR", got)
	}
	must(t, st.SetProjectAbbrev("herrscher", Abbrev{}, PersonActor("alice"), orgNow()))
	if got := st.Projects[0].Abbrev.String(); got != "" {
		t.Fatalf("abbrev = %q after clear, want none", got)
	}
}
