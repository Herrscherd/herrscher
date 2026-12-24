package state

import (
	"errors"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/organisation"
)

func issueProjectInvite(t *testing.T, st *State, role ProjectRole, token string, expires time.Time) {
	t.Helper()
	must(t, st.IssueProjectInvite("herrscher", role, PersonActor("alice"), organisation.InviteDigest(token), expires, orgNow()))
}

func TestAnInvitedPersonJoinsWithTheInvitedRole(t *testing.T) {
	st := newGovernedProjectState(t)
	issueProjectInvite(t, st, ProjectRoleWrite, "token-bob", orgNow().Add(time.Hour))

	name, role, err := st.AcceptProjectInvite(organisation.InviteDigest("token-bob"), PersonActor("bob"), orgNow())
	must(t, err)
	if name != "herrscher" || role != ProjectRoleWrite {
		t.Fatalf("joined %q as %q, want herrscher as write", name, role)
	}
	if err := st.RequireProjectRole("herrscher", PersonActor("bob"), ProjectRoleWrite); err != nil {
		t.Fatalf("bob cannot write after joining: %v", err)
	}
	if !errors.Is(st.RequireProjectAdmin("herrscher", PersonActor("bob")), ErrProjectRole) {
		t.Fatal("bob manages the project through an write invitation")
	}
	project, _ := st.FindProject("herrscher")
	last := project.Journal[len(project.Journal)-1]
	if last.Action != ProjectActionMemberAdded || last.Subject != "bob" || last.By != "bob" {
		t.Fatalf("journal entry = %+v, want bob's own join", last)
	}
}

func acceptInvite(st *State, token, person string) error {
	_, _, err := st.AcceptProjectInvite(organisation.InviteDigest(token), PersonActor(person), orgNow())
	return err
}

func TestAnInviteIsSingleUse(t *testing.T) {
	st := newGovernedProjectState(t)
	issueProjectInvite(t, st, ProjectRoleRead, "token-carol", orgNow().Add(time.Hour))
	must(t, acceptInvite(st, "token-carol", "carol"))

	_, _, err := st.AcceptProjectInvite(organisation.InviteDigest("token-carol"), PersonActor("carol"), orgNow())
	if !errors.Is(err, organisation.ErrInviteUnknown) {
		t.Fatalf("second accept error = %v, want organisation.ErrInviteUnknown", err)
	}
}

func TestAnExpiredInviteIsRefusedAndDropped(t *testing.T) {
	st := newGovernedProjectState(t)
	issueProjectInvite(t, st, ProjectRoleRead, "token-old", orgNow().Add(time.Minute))

	_, _, err := st.AcceptProjectInvite(organisation.InviteDigest("token-old"), PersonActor("bob"), orgNow().Add(time.Hour))
	if !errors.Is(err, organisation.ErrInviteExpired) {
		t.Fatalf("accept after expiry = %v, want organisation.ErrInviteExpired", err)
	}
	if err := st.RequireProjectRole("herrscher", PersonActor("bob"), ProjectRoleRead); !errors.Is(err, ErrProjectNotMember) {
		t.Fatal("bob joined through an expired invitation")
	}
	if err := acceptInvite(st, "token-old", "bob"); !errors.Is(err, organisation.ErrInviteUnknown) {
		t.Fatalf("expired invitation still held: %v", err)
	}
}

func TestOnlyAnAdminIssuesAnInvite(t *testing.T) {
	st := newGovernedProjectState(t)
	must(t, st.AddProjectMember("herrscher", "bob", ProjectRoleRead, PersonActor("alice"), orgNow()))

	err := st.IssueProjectInvite("herrscher", ProjectRoleRead, PersonActor("bob"), organisation.InviteDigest("t"), orgNow().Add(time.Hour), orgNow())
	if !errors.Is(err, ErrProjectRole) {
		t.Fatalf("a read-only member issued an invite: %v, want ErrProjectRole", err)
	}
	err = st.IssueProjectInvite("herrscher", ProjectRoleRead, PersonActor("carol"), organisation.InviteDigest("t"), orgNow().Add(time.Hour), orgNow())
	if !errors.Is(err, ErrProjectNotMember) {
		t.Fatalf("a stranger issued an invite: %v, want ErrProjectNotMember", err)
	}
}

func TestAnOpenProjectCannotBeInvitedTo(t *testing.T) {
	st := newOrgState(t)
	must(t, st.AddProject(Project{Name: "open", Repos: []string{"open"}}))

	err := st.IssueProjectInvite("open", ProjectRoleRead, PersonActor(LocalPersonID), organisation.InviteDigest("t"), orgNow().Add(time.Hour), orgNow())
	if !errors.Is(err, ErrProjectNotGoverned) {
		t.Fatalf("invite to an open project = %v, want ErrProjectNotGoverned", err)
	}
}

func TestAnUnknownInviteTokenIsRefused(t *testing.T) {
	st := newGovernedProjectState(t)
	if err := acceptInvite(st, "never-issued", "bob"); !errors.Is(err, organisation.ErrInviteUnknown) {
		t.Fatalf("accept of an unknown token = %v, want organisation.ErrInviteUnknown", err)
	}
}

func TestAnInviteCannotAddAnUnregisteredPerson(t *testing.T) {
	st := newGovernedProjectState(t)
	issueProjectInvite(t, st, ProjectRoleRead, "token-ghost", orgNow().Add(time.Hour))
	if err := acceptInvite(st, "token-ghost", "ghost"); !errors.Is(err, ErrProjectMemberUnknown) {
		t.Fatalf("accept by an unregistered person = %v, want ErrProjectMemberUnknown", err)
	}
}

func TestADemotedIssuerCannotLetAnInviteJoin(t *testing.T) {
	st := newGovernedProjectState(t)
	must(t, st.AddProjectMember("herrscher", "bob", ProjectRoleAdmin, PersonActor("alice"), orgNow()))
	issueProjectInvite(t, st, ProjectRoleRead, "token-dan", orgNow().Add(time.Hour))
	must(t, st.SetProjectMemberRole("herrscher", "alice", ProjectRoleWrite, PersonActor("bob"), orgNow()))

	if err := acceptInvite(st, "token-dan", "carol"); !errors.Is(err, ErrProjectRole) {
		t.Fatalf("accept by an invite of a demoted issuer = %v, want ErrProjectRole", err)
	}
	if len(st.ProjectInvites) != 0 {
		t.Fatalf("refused invite stays held: %d held, want it spent like the other refusals", len(st.ProjectInvites))
	}
}

func TestARevokedInviteNoLongerJoins(t *testing.T) {
	st := newGovernedProjectState(t)
	issueProjectInvite(t, st, ProjectRoleRead, "token-rev", orgNow().Add(time.Hour))

	name, err := st.RevokeProjectInvite(organisation.InviteDigest("token-rev"), PersonActor("alice"))
	must(t, err)
	if name != "herrscher" {
		t.Fatalf("revoked invite of %q, want herrscher", name)
	}
	if err := acceptInvite(st, "token-rev", "bob"); !errors.Is(err, organisation.ErrInviteUnknown) {
		t.Fatalf("accept of a revoked invite = %v, want organisation.ErrInviteUnknown", err)
	}
}

func TestOnlyAnAdminRevokesAnInvite(t *testing.T) {
	st := newGovernedProjectState(t)
	must(t, st.AddProjectMember("herrscher", "bob", ProjectRoleRead, PersonActor("alice"), orgNow()))
	issueProjectInvite(t, st, ProjectRoleRead, "token-keep", orgNow().Add(time.Hour))

	if _, err := st.RevokeProjectInvite(organisation.InviteDigest("token-keep"), PersonActor("bob")); !errors.Is(err, ErrProjectRole) {
		t.Fatalf("read-only member revoked an invite: %v, want ErrProjectRole", err)
	}
	if _, err := st.RevokeProjectInvite(organisation.InviteDigest("token-keep"), PersonActor("carol")); !errors.Is(err, ErrProjectNotMember) {
		t.Fatalf("stranger revoked an invite: %v, want ErrProjectNotMember", err)
	}
	if _, err := st.RevokeProjectInvite(organisation.InviteDigest("never-issued"), PersonActor("alice")); !errors.Is(err, organisation.ErrInviteUnknown) {
		t.Fatalf("revoke of an unknown token = %v, want organisation.ErrInviteUnknown", err)
	}
}
