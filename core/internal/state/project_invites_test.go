package state

import (
	"errors"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/organisation"
	"github.com/Herrscherd/herrscher/core/internal/projects"
)

func issueProjectInvite(t *testing.T, st *State, role projects.Role, token string, expires time.Time) {
	t.Helper()
	must(t, st.IssueProjectInvite("herrscher", role, authz.PersonActor("alice"), organisation.InviteDigest(token), expires, orgNow()))
}

func TestAnInvitedPersonJoinsWithTheInvitedRole(t *testing.T) {
	st := newGovernedProjectState(t)
	issueProjectInvite(t, st, projects.RoleWrite, "token-bob", orgNow().Add(time.Hour))

	name, role, err := st.AcceptProjectInvite(organisation.InviteDigest("token-bob"), authz.PersonActor("bob"), orgNow())
	must(t, err)
	if name != "herrscher" || role != projects.RoleWrite {
		t.Fatalf("joined %q as %q, want herrscher as write", name, role)
	}
	if err := st.RequireProjectRole("herrscher", authz.PersonActor("bob"), projects.RoleWrite); err != nil {
		t.Fatalf("bob cannot write after joining: %v", err)
	}
	if !errors.Is(st.RequireProjectAdmin("herrscher", authz.PersonActor("bob")), projects.ErrRole) {
		t.Fatal("bob manages the project through an write invitation")
	}
	project, _ := st.FindProject("herrscher")
	last := project.Journal[len(project.Journal)-1]
	if last.Action != projects.ActionMemberAdded || last.Subject != "bob" || last.By != "bob" {
		t.Fatalf("journal entry = %+v, want bob's own join", last)
	}
}

func acceptInvite(st *State, token, person string) error {
	_, _, err := st.AcceptProjectInvite(organisation.InviteDigest(token), authz.PersonActor(person), orgNow())
	return err
}

func TestAnInviteIsSingleUse(t *testing.T) {
	st := newGovernedProjectState(t)
	issueProjectInvite(t, st, projects.RoleRead, "token-carol", orgNow().Add(time.Hour))
	must(t, acceptInvite(st, "token-carol", "carol"))

	_, _, err := st.AcceptProjectInvite(organisation.InviteDigest("token-carol"), authz.PersonActor("carol"), orgNow())
	if !errors.Is(err, organisation.ErrInviteUnknown) {
		t.Fatalf("second accept error = %v, want organisation.ErrInviteUnknown", err)
	}
}

func TestAnExpiredInviteIsRefusedAndDropped(t *testing.T) {
	st := newGovernedProjectState(t)
	issueProjectInvite(t, st, projects.RoleRead, "token-old", orgNow().Add(time.Minute))

	_, _, err := st.AcceptProjectInvite(organisation.InviteDigest("token-old"), authz.PersonActor("bob"), orgNow().Add(time.Hour))
	if !errors.Is(err, organisation.ErrInviteExpired) {
		t.Fatalf("accept after expiry = %v, want organisation.ErrInviteExpired", err)
	}
	if err := st.RequireProjectRole("herrscher", authz.PersonActor("bob"), projects.RoleRead); !errors.Is(err, projects.ErrNotMember) {
		t.Fatal("bob joined through an expired invitation")
	}
	if err := acceptInvite(st, "token-old", "bob"); !errors.Is(err, organisation.ErrInviteUnknown) {
		t.Fatalf("expired invitation still held: %v", err)
	}
}

func TestOnlyAnAdminIssuesAnInvite(t *testing.T) {
	st := newGovernedProjectState(t)
	must(t, st.AddProjectMember("herrscher", "bob", projects.RoleRead, authz.PersonActor("alice"), orgNow()))

	err := st.IssueProjectInvite("herrscher", projects.RoleRead, authz.PersonActor("bob"), organisation.InviteDigest("t"), orgNow().Add(time.Hour), orgNow())
	if !errors.Is(err, projects.ErrRole) {
		t.Fatalf("a read-only member issued an invite: %v, want ErrRole", err)
	}
	err = st.IssueProjectInvite("herrscher", projects.RoleRead, authz.PersonActor("carol"), organisation.InviteDigest("t"), orgNow().Add(time.Hour), orgNow())
	if !errors.Is(err, projects.ErrNotMember) {
		t.Fatalf("a stranger issued an invite: %v, want ErrNotMember", err)
	}
}

func TestAnOpenProjectCannotBeInvitedTo(t *testing.T) {
	st := newOrgState(t)
	must(t, st.AddProject(projects.Project{Name: "open", Repos: []string{"open"}}))

	err := st.IssueProjectInvite("open", projects.RoleRead, authz.PersonActor(authz.LocalPersonID), organisation.InviteDigest("t"), orgNow().Add(time.Hour), orgNow())
	if !errors.Is(err, projects.ErrNotGoverned) {
		t.Fatalf("invite to an open project = %v, want ErrNotGoverned", err)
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
	issueProjectInvite(t, st, projects.RoleRead, "token-ghost", orgNow().Add(time.Hour))
	if err := acceptInvite(st, "token-ghost", "ghost"); !errors.Is(err, projects.ErrMemberUnknown) {
		t.Fatalf("accept by an unregistered person = %v, want ErrMemberUnknown", err)
	}
}

func TestADemotedIssuerCannotLetAnInviteJoin(t *testing.T) {
	st := newGovernedProjectState(t)
	must(t, st.AddProjectMember("herrscher", "bob", projects.RoleAdmin, authz.PersonActor("alice"), orgNow()))
	issueProjectInvite(t, st, projects.RoleRead, "token-dan", orgNow().Add(time.Hour))
	must(t, st.SetProjectMemberRole("herrscher", "alice", projects.RoleWrite, authz.PersonActor("bob"), orgNow()))

	if err := acceptInvite(st, "token-dan", "carol"); !errors.Is(err, projects.ErrRole) {
		t.Fatalf("accept by an invite of a demoted issuer = %v, want ErrRole", err)
	}
	if len(st.ProjectInvites) != 0 {
		t.Fatalf("refused invite stays held: %d held, want it spent like the other refusals", len(st.ProjectInvites))
	}
}

func TestARevokedInviteNoLongerJoins(t *testing.T) {
	st := newGovernedProjectState(t)
	issueProjectInvite(t, st, projects.RoleRead, "token-rev", orgNow().Add(time.Hour))

	name, err := st.RevokeProjectInvite(organisation.InviteDigest("token-rev"), authz.PersonActor("alice"))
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
	must(t, st.AddProjectMember("herrscher", "bob", projects.RoleRead, authz.PersonActor("alice"), orgNow()))
	issueProjectInvite(t, st, projects.RoleRead, "token-keep", orgNow().Add(time.Hour))

	if _, err := st.RevokeProjectInvite(organisation.InviteDigest("token-keep"), authz.PersonActor("bob")); !errors.Is(err, projects.ErrRole) {
		t.Fatalf("read-only member revoked an invite: %v, want ErrRole", err)
	}
	if _, err := st.RevokeProjectInvite(organisation.InviteDigest("token-keep"), authz.PersonActor("carol")); !errors.Is(err, projects.ErrNotMember) {
		t.Fatalf("stranger revoked an invite: %v, want ErrNotMember", err)
	}
	if _, err := st.RevokeProjectInvite(organisation.InviteDigest("never-issued"), authz.PersonActor("alice")); !errors.Is(err, organisation.ErrInviteUnknown) {
		t.Fatalf("revoke of an unknown token = %v, want organisation.ErrInviteUnknown", err)
	}
}
