package organisation_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/organisation"
)

func acme() organisation.Org {
	org, _ := organisation.Found("acme", "ana").Joined("bob", organisation.RoleMember)
	return org
}

func TestTheFounderAdministersTheOrganisation(t *testing.T) {
	if role, member := organisation.Found("acme", "ana").RoleOf("ana"); !member || role != organisation.RoleAdmin {
		t.Fatalf("founder = %q (member %v), want an admin", role, member)
	}
}

func TestAnAdministratorHoldsEveryRoleAndAMemberOnlyTheirs(t *testing.T) {
	cases := []struct {
		person   string
		required organisation.Role
		want     error
	}{
		{"ana", organisation.RoleAdmin, nil},
		{"ana", organisation.RoleMember, nil},
		{"bob", organisation.RoleMember, nil},
		{"bob", organisation.RoleAdmin, organisation.ErrRole},
		{"carol", organisation.RoleMember, organisation.ErrNotMember},
	}
	for _, tc := range cases {
		if err := acme().Require(tc.person, tc.required); !errors.Is(err, tc.want) {
			t.Errorf("%s as %s: err = %v, want %v", tc.person, tc.required, err, tc.want)
		}
	}
}

func TestTheLastAdministratorStaysWhileOthersDo(t *testing.T) {
	if err := acme().MayLeave("ana"); !errors.Is(err, organisation.ErrLastAdmin) {
		t.Errorf("leave = %v, want ErrLastAdmin", err)
	}
	if err := acme().MayLeave("bob"); err != nil {
		t.Errorf("a member may leave: %v", err)
	}
	if err := acme().Without("bob").MayLeave("ana"); err != nil {
		t.Errorf("the only member may leave: %v", err)
	}
	if err := acme().Without("bob").MayRemove("ana"); !errors.Is(err, organisation.ErrLastAdmin) {
		t.Errorf("remove = %v, want ErrLastAdmin", err)
	}
}

func TestOnlyAnOrganisationThatHoldsNothingMayEmpty(t *testing.T) {
	alone := acme().Without("bob")
	if err := alone.MayEmpty(true, false); !errors.Is(err, organisation.ErrOwnsConnections) {
		t.Errorf("with a connection = %v, want ErrOwnsConnections", err)
	}
	if err := alone.MayEmpty(false, true); !errors.Is(err, organisation.ErrOwnsSkills) {
		t.Errorf("with a skill = %v, want ErrOwnsSkills", err)
	}
	if err := alone.MayEmpty(false, false); err != nil {
		t.Errorf("with nothing: %v", err)
	}
	if err := acme().MayEmpty(true, true); err != nil {
		t.Errorf("with a member left behind: %v", err)
	}
}

func TestJoiningAgainKeepsTheRoleAlreadyHeld(t *testing.T) {
	again, role := acme().Joined("ana", organisation.RoleMember)
	if role != organisation.RoleAdmin || len(again.Members) != 2 {
		t.Fatalf("joined again as %q among %d members, want the admin role among 2", role, len(again.Members))
	}
}

func TestAChangeLeavesTheOrganisationItStartsFromAlone(t *testing.T) {
	org := acme()
	org.Without("ana")
	org.Joined("carol", organisation.RoleMember)
	if len(org.Members) != 2 || org.Members[0].Person != "ana" {
		t.Fatalf("members = %+v, want ana and bob untouched", org.Members)
	}
}

func TestEveryRoleNameIsReadAndAnyOtherWordIsRefused(t *testing.T) {
	for _, name := range organisation.RoleNames() {
		if _, err := organisation.ParseRole(name); err != nil {
			t.Errorf("%q: %v", name, err)
		}
	}
	if _, err := organisation.ParseRole("intrus"); !errors.Is(err, organisation.ErrRoleWord) {
		t.Errorf("err = %v, want ErrRoleWord", err)
	}
}

func TestAnIdentityIsLocalOrAKindAndAnID(t *testing.T) {
	for identity, want := range map[string]bool{"local": true, "chat:1": true, "chat:": false, ":1": false, "chat": false, "chat: 1": false} {
		if got := organisation.ValidIdentity(identity); got != want {
			t.Errorf("ValidIdentity(%q) = %v, want %v", identity, got, want)
		}
	}
}

func TestARefusalNamesWhatItIsAboutAndKeepsItsCause(t *testing.T) {
	messages := clitext.NewMessages()
	cases := []struct {
		refused error
		cause   error
		names   []string
	}{
		{organisation.Unknown("acme"), organisation.ErrUnknown, []string{"acme"}},
		{acme().Require("carol", organisation.RoleMember), organisation.ErrNotMember, []string{"acme", "carol"}},
		{acme().Require("bob", organisation.RoleAdmin), organisation.ErrRole, []string{"acme", "admin"}},
		{acme().MayLeave("ana"), organisation.ErrLastAdmin, []string{"acme"}},
		{organisation.UnknownPerson("sam"), organisation.ErrPersonUnknown, []string{"sam"}},
		{&organisation.PersonError{Cause: organisation.ErrIdentityLinked, Person: "sam", Identity: "chat:1"}, organisation.ErrIdentityLinked, []string{"chat:1"}},
	}
	for _, tc := range cases {
		explained := organisation.Explain(messages, tc.refused)
		if !errors.Is(explained, tc.cause) {
			t.Errorf("%v no longer carries %v", explained, tc.cause)
		}
		for _, name := range tc.names {
			if !strings.Contains(explained.Error(), name) {
				t.Errorf("%q does not name %q", explained, name)
			}
		}
	}
}

func TestAnyOtherErrorIsLeftAsItIs(t *testing.T) {
	other := errors.New("disk full")
	if got := organisation.Explain(clitext.NewMessages(), other); !errors.Is(got, other) || got.Error() != other.Error() {
		t.Fatalf("explained = %v, want it untouched", got)
	}
}
