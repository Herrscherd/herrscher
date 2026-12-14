package state

import (
	"errors"
	"testing"
	"time"
)

func issueProjectInvite(t *testing.T, st *State, role ProjectRole, issuer, token string, expires time.Time) {
	t.Helper()
	must(t, st.IssueProjectInvite("herrscher", role, issuer, InviteDigest(token), expires, orgNow()))
}

func TestAnInvitedPersonJoinsWithTheInvitedRole(t *testing.T) {
	st := newGovernedProjectState(t)
	issueProjectInvite(t, st, ProjectRoleWrite, "alice", "token-bob", orgNow().Add(time.Hour))

	name, role, err := st.AcceptProjectInvite(InviteDigest("token-bob"), "bob", orgNow())
	must(t, err)
	if name != "herrscher" || role != ProjectRoleWrite {
		t.Fatalf("joined %q as %q, want herrscher as ecrire", name, role)
	}
	if right := st.ProjectRightOn("herrscher", "bob"); !right.Writes() || right.Manages() {
		t.Fatalf("bob's right = %+v, want to write and not manage", right)
	}
	project, _ := st.FindProject("herrscher")
	last := project.Journal[len(project.Journal)-1]
	if last.Action != ProjectActionMemberAdded || last.Subject != "bob" || last.By != "bob" {
		t.Fatalf("journal entry = %+v, want bob's own join", last)
	}
}

func acceptInvite(st *State, token, person string) error {
	_, _, err := st.AcceptProjectInvite(InviteDigest(token), person, orgNow())
	return err
}

func TestAnInviteIsSingleUse(t *testing.T) {
	st := newGovernedProjectState(t)
	issueProjectInvite(t, st, ProjectRoleRead, "alice", "token-carol", orgNow().Add(time.Hour))
	must(t, acceptInvite(st, "token-carol", "carol"))

	_, _, err := st.AcceptProjectInvite(InviteDigest("token-carol"), "carol", orgNow())
	if !errors.Is(err, ErrInviteUnknown) {
		t.Fatalf("second accept error = %v, want ErrInviteUnknown", err)
	}
}

func TestAnExpiredInviteIsRefusedAndDropped(t *testing.T) {
	st := newGovernedProjectState(t)
	issueProjectInvite(t, st, ProjectRoleRead, "alice", "token-old", orgNow().Add(time.Minute))

	_, _, err := st.AcceptProjectInvite(InviteDigest("token-old"), "bob", orgNow().Add(time.Hour))
	if !errors.Is(err, ErrInviteExpired) {
		t.Fatalf("accept after expiry = %v, want ErrInviteExpired", err)
	}
	if right := st.ProjectRightOn("herrscher", "bob"); right.Member {
		t.Fatal("bob joined through an expired invitation")
	}
	if err := acceptInvite(st, "token-old", "bob"); !errors.Is(err, ErrInviteUnknown) {
		t.Fatalf("expired invitation still held: %v", err)
	}
}

func TestOnlyAnAdminIssuesAnInvite(t *testing.T) {
	st := newGovernedProjectState(t)
	must(t, st.AddProjectMember("herrscher", "bob", ProjectRoleRead, "alice", orgNow()))

	err := st.IssueProjectInvite("herrscher", ProjectRoleRead, "bob", InviteDigest("t"), orgNow().Add(time.Hour), orgNow())
	if !errors.Is(err, ErrProjectRole) {
		t.Fatalf("a read-only member issued an invite: %v, want ErrProjectRole", err)
	}
	err = st.IssueProjectInvite("herrscher", ProjectRoleRead, "carol", InviteDigest("t"), orgNow().Add(time.Hour), orgNow())
	if !errors.Is(err, ErrProjectNotMember) {
		t.Fatalf("a stranger issued an invite: %v, want ErrProjectNotMember", err)
	}
}

func TestAnOpenProjectCannotBeInvitedTo(t *testing.T) {
	st := newOrgState(t)
	must(t, st.AddProject(Project{Name: "open", Repos: []string{"open"}}))

	err := st.IssueProjectInvite("open", ProjectRoleRead, LocalPersonID, InviteDigest("t"), orgNow().Add(time.Hour), orgNow())
	if !errors.Is(err, ErrProjectNotGoverned) {
		t.Fatalf("invite to an open project = %v, want ErrProjectNotGoverned", err)
	}
}

func TestAnUnknownInviteTokenIsRefused(t *testing.T) {
	st := newGovernedProjectState(t)
	if err := acceptInvite(st, "never-issued", "bob"); !errors.Is(err, ErrInviteUnknown) {
		t.Fatalf("accept of an unknown token = %v, want ErrInviteUnknown", err)
	}
}

func TestAnInviteCannotAddAnUnregisteredPerson(t *testing.T) {
	st := newGovernedProjectState(t)
	issueProjectInvite(t, st, ProjectRoleRead, "alice", "token-ghost", orgNow().Add(time.Hour))
	if err := acceptInvite(st, "token-ghost", "ghost"); !errors.Is(err, ErrProjectMemberUnknown) {
		t.Fatalf("accept by an unregistered person = %v, want ErrProjectMemberUnknown", err)
	}
}
