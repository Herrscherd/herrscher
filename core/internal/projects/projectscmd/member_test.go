package projectscmd_test

import (
	"encoding/json"
	"slices"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/organisation"
	"github.com/Herrscherd/herrscher/core/internal/projects"
)

func TestAnOpenProjectIsGivenItsFirstMemberByTheLocalPersonOnly(t *testing.T) {
	opened := openShop(t, "api")
	argv := []string{"project", "add", "--project", shop, "--member", "sam", "--role", "admin"}
	opened.refused(t, admin, projects.ErrRole, argv...)
	for _, principal := range []string{unlinked, ""} {
		opened.refused(t, principal, authz.ErrCallerUnlinked, argv...)
	}
	if members := opened.project(t).Members; len(members) != 0 {
		t.Fatalf("the refused adds left the members %v", members)
	}
	opened.must(t, owner, argv...)
}

func TestAnUnlinkedDeviceSetsAnElementOfAnOpenProjectOnly(t *testing.T) {
	argv := []string{"project", "element", "--project", shop, "--kind", "repo", "--ref", "api", "--visibility", "private"}
	openShop(t, "api").must(t, unlinked, argv...)
	governedShop(t, "api").refused(t, unlinked, projects.ErrUnknown, argv...)
}

func TestAChangeNeverRevealsAProjectTheCallerMayNotSee(t *testing.T) {
	opened := governedShop(t, "api")
	changes := [][]string{
		{"abbrev-set", "--abbrev", "sh"},
		{"abbrev-clear"},
		{"repo-add", "--repo", "web"},
		{"repo-remove", "--repo", "api"},
		{"add", "--member", "max", "--role", "read"},
		{"remove", "--member", "lea"},
		{"role", "--member", "lea", "--role", "write"},
		{"invite", "--role", "read"},
		{"host-add", "--host", "box"},
		{"visibility", "--visibility", "public"},
		{"element", "--kind", "repo", "--ref", "api", "--visibility", "public"},
	}
	for _, change := range changes {
		argv := slices.Concat([]string{"project", change[0], "--project", shop}, change[1:])
		for _, principal := range []string{guest, unlinked} {
			opened.refused(t, principal, projects.ErrUnknown, argv...)
		}
		opened.refused(t, reader, projects.ErrRole, argv...)
	}
}

func TestAnAdminManagesTheMembersOfTheProject(t *testing.T) {
	opened := governedShop(t)
	lea := authz.PersonActor("lea")
	opened.must(t, admin, "project", "role", "--project", shop, "--member", "lea", "--role", "write")
	opened.requireRole(t, lea, projects.RoleWrite)
	opened.must(t, admin, "project", "remove", "--project", shop, "--member", "lea")
	if role, held := opened.roleOf("lea"); held {
		t.Fatalf("lea still holds %q after leaving", role)
	}
	opened.refused(t, admin, projects.ErrLastOwner, "project", "remove", "--project", shop, "--member", "sam")
	opened.refused(t, admin, projects.ErrMemberUnknown, "project", "add", "--project", shop, "--member", "ghost", "--role", "read")
}

func TestAnInvitedPersonJoinsWithTheInvitedRole(t *testing.T) {
	opened := governedShop(t)
	opened.must(t, guest, "project", "join", opened.invited(t, "write"))
	opened.requireRole(t, authz.PersonActor("max"), projects.RoleWrite)
}

func TestAnUnlinkedHumanCannotJoinAProject(t *testing.T) {
	opened := governedShop(t)
	opened.refused(t, unlinked, authz.ErrCallerUnlinked, "project", "join", opened.invited(t, "read"))
	if members := opened.project(t).Members; len(members) != 2 {
		t.Fatalf("the refused join left the members %v", members)
	}
}

func TestARevokedInvitationCannotBeJoined(t *testing.T) {
	opened := governedShop(t)
	token := opened.invited(t, "write")
	opened.refused(t, reader, projects.ErrRole, "project", "invite-revoke", token)
	opened.must(t, admin, "project", "invite-revoke", token)
	opened.refused(t, guest, organisation.ErrInviteUnknown, "project", "join", token)
}

func TestAnInvitationExpiresAfterADay(t *testing.T) {
	opened := governedShop(t)
	token := opened.invited(t, "write")
	opened.now = opened.now.Add(24*time.Hour + time.Second)
	opened.refused(t, guest, organisation.ErrInviteExpired, "project", "join", token)
}

func TestAnInvitationAnswersItsRoleAndTokenInJSON(t *testing.T) {
	opened := governedShop(t)
	var view struct {
		Name    string `json:"name"`
		Role    string `json:"role"`
		Expires string `json:"expires"`
		Token   string `json:"token"`
	}
	body := opened.must(t, admin, "project", "invite", "--project", shop, "--role", "read", "--json")
	if err := json.Unmarshal([]byte(body), &view); err != nil {
		t.Fatal(err)
	}
	if view.Name != shop || view.Role != "read" || view.Expires != "2026-12-25T09:00:00Z" {
		t.Fatalf("the invitation is %+v, want a day of the read role in %s", view, shop)
	}
	opened.must(t, guest, "project", "join", view.Token)
}

func (d *desk) roleOf(person string) (projects.Role, bool) {
	project, _ := d.store.FindProject(shop)
	for _, member := range project.Members {
		if member.Member == person {
			return member.Role, true
		}
	}
	return "", false
}

func (d *desk) requireRole(t *testing.T, person authz.Actor, want projects.Role) {
	t.Helper()
	if role, _ := d.roleOf(person.Person); role != want {
		t.Fatalf("%s holds %q, want %q", person.Person, role, want)
	}
}
