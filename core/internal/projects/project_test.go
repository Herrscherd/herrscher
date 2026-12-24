package projects_test

import (
	"errors"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/projects"
)

func changedAt() time.Time {
	return time.Date(2026, 12, 24, 9, 0, 0, 0, time.UTC)
}

func inAcme(org, person string) bool {
	return org == "acme" && person == "bob"
}

func governed(t *testing.T) *projects.Project {
	t.Helper()
	project := &projects.Project{Name: "herrscher", Repos: []string{"web"}}
	if err := project.AddMember("org:acme", projects.RoleWrite, authz.PersonActor("alice"), changedAt()); err != nil {
		t.Fatal(err)
	}
	return project
}

func TestAMemberOfAnOrganisationInheritsItsRole(t *testing.T) {
	project := governed(t)
	bob := authz.PersonActor("bob")
	if err := project.Require(bob, projects.RoleWrite, inAcme); err != nil {
		t.Fatalf("write through the organisation = %v, want an admission", err)
	}
	if err := project.RequireAdmin(bob, inAcme); !errors.Is(err, projects.ErrRole) {
		t.Fatalf("administer through a writing organisation = %v, want ErrRole", err)
	}
	if err := project.Require(authz.PersonActor("carol"), projects.RoleRead, inAcme); !errors.Is(err, projects.ErrNotMember) {
		t.Fatalf("read by a stranger = %v, want ErrNotMember", err)
	}
	if err := project.Require(authz.Actor{Principal: "chat:9"}, projects.RoleRead, inAcme); !errors.Is(err, authz.ErrCallerUnlinked) {
		t.Fatalf("read by an unlinked caller = %v, want ErrCallerUnlinked", err)
	}
}

func TestAnOrganisationThatLeavesTakesItsConnectionsAlong(t *testing.T) {
	project := governed(t)
	alice := authz.PersonActor("alice")
	for _, connection := range []string{"testbackend:hers", "testbackend:theirs"} {
		if err := project.AttachConnection(connection, alice, changedAt()); err != nil {
			t.Fatal(err)
		}
	}
	ownerOf := func(connection string) string {
		if connection == "testbackend:theirs" {
			return "org:acme"
		}
		return "alice"
	}
	if err := project.RemoveMember("org:acme", ownerOf, alice, changedAt()); err != nil {
		t.Fatal(err)
	}
	if len(project.Connections) != 1 || project.Connections[0] != "testbackend:hers" {
		t.Fatalf("connections = %v, want the one of the remaining member", project.Connections)
	}
	if err := project.RemoveMember("alice", ownerOf, alice, changedAt()); !errors.Is(err, projects.ErrLastOwner) {
		t.Fatalf("removing the last admin = %v, want ErrLastOwner", err)
	}
}

func TestAnElementIsNamedByWhatTheProjectHolds(t *testing.T) {
	project := governed(t)
	reaches := func(kind projects.ElementKind, ref string) bool {
		return kind == projects.ElementSession && ref == "lead"
	}
	cases := []struct {
		kind projects.ElementKind
		ref  string
		want error
	}{
		{projects.ElementRepo, "web", nil},
		{projects.ElementRepo, "api", projects.ErrRepoNotInProject},
		{projects.ElementMemory, "herrscher", nil},
		{projects.ElementMemory, "neublox", projects.ErrElementUnknown},
		{projects.ElementSession, "lead", nil},
		{projects.ElementSession, "other", projects.ErrElementUnknown},
		{projects.ElementSchedule, "nightly", projects.ErrElementUnknown},
	}
	for _, tc := range cases {
		if err := project.RequireElement(tc.kind, tc.ref, reaches); !errors.Is(err, tc.want) {
			t.Errorf("%s %q = %v, want %v", tc.kind, tc.ref, err, tc.want)
		}
	}
}

func TestAWordOfAClosedSetIsReadWhateverItsCaseAndSpaces(t *testing.T) {
	role, err := projects.ParseRole(" Admin ")
	if err != nil || role != projects.RoleAdmin {
		t.Fatalf("role = %q, %v, want admin", role, err)
	}
	visibility, err := projects.ParseVisibility("PUBLIC")
	if err != nil || visibility != projects.VisibilityPublic {
		t.Fatalf("visibility = %q, %v, want public", visibility, err)
	}
}

func TestAnInvitationEndsAtItsExpiry(t *testing.T) {
	invite := projects.Invite{ExpiresAt: changedAt()}
	if invite.Expired(changedAt().Add(-time.Second)) || !invite.Expired(changedAt()) {
		t.Fatal("an invitation is valid until its expiry, and not from it")
	}
}
