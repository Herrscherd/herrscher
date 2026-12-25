package state

import (
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/organisation"
)

func orgNow() time.Time {
	return time.Date(2026, 12, 14, 10, 0, 0, 0, time.UTC)
}

func newOrgState(t *testing.T) *State {
	t.Helper()
	st, err := LoadState(filepath.Join(t.TempDir(), "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	for _, person := range []string{"alice", "bob", "carol"} {
		if err := st.AddPerson(organisation.Person{ID: person, Name: person}); err != nil {
			t.Fatal(err)
		}
	}
	return st
}

func TestAnOrgCreatorIsItsFirstAdmin(t *testing.T) {
	st := newOrgState(t)
	if err := st.CreateOrg("vsk", "alice"); err != nil {
		t.Fatal(err)
	}
	if role, ok := st.OrgRoleOf("vsk", "alice"); !ok || role != organisation.RoleAdmin {
		t.Fatalf("creator holds (%q, %v), want admin", role, ok)
	}
	if err := st.CreateOrg("vsk", "bob"); !errors.Is(err, organisation.ErrExists) {
		t.Fatalf("second create = %v, want organisation.ErrExists", err)
	}
}

func TestAnOrgRoleCheckNamesTheRequiredRole(t *testing.T) {
	st := newOrgState(t)
	if err := st.CreateOrg("vsk", "alice"); err != nil {
		t.Fatal(err)
	}
	if err := st.IssueInvite("vsk", organisation.RoleMember, "alice", organisation.InviteDigest("tok"), orgNow().Add(time.Hour), orgNow()); err != nil {
		t.Fatal(err)
	}
	if _, _, err := st.AcceptInvite(organisation.InviteDigest("tok"), "bob", orgNow()); err != nil {
		t.Fatal(err)
	}
	err := st.RequireOrgRole("vsk", "bob", organisation.RoleAdmin)
	var roleErr *organisation.RefusalError
	if !errors.Is(err, organisation.ErrRole) || !errors.As(err, &roleErr) || roleErr.Required != organisation.RoleAdmin {
		t.Fatalf("member asking for admin = %v, want organisation.RefusalError naming admin", err)
	}
	if err := st.RequireOrgRole("vsk", "alice", organisation.RoleMember); err != nil {
		t.Fatalf("admin passing a member check = %v", err)
	}
}

func TestAnUnknownOrgAndAStrangerGetTypedErrors(t *testing.T) {
	st := newOrgState(t)
	if err := st.RequireOrgRole("nope", "alice", organisation.RoleMember); !errors.Is(err, organisation.ErrUnknown) {
		t.Fatalf("unknown org = %v, want organisation.ErrUnknown", err)
	}
	if err := st.CreateOrg("vsk", "alice"); err != nil {
		t.Fatal(err)
	}
	if err := st.RequireOrgRole("vsk", "bob", organisation.RoleMember); !errors.Is(err, organisation.ErrNotMember) {
		t.Fatalf("stranger = %v, want organisation.ErrNotMember", err)
	}
}

func TestAnInviteIsSingleUseAndExpires(t *testing.T) {
	st := newOrgState(t)
	if err := st.CreateOrg("vsk", "alice"); err != nil {
		t.Fatal(err)
	}
	if err := st.IssueInvite("vsk", organisation.RoleMember, "alice", organisation.InviteDigest("once"), orgNow().Add(time.Hour), orgNow()); err != nil {
		t.Fatal(err)
	}
	if _, _, err := st.AcceptInvite(organisation.InviteDigest("once"), "bob", orgNow()); err != nil {
		t.Fatal(err)
	}
	if _, _, err := st.AcceptInvite(organisation.InviteDigest("once"), "bob", orgNow()); !errors.Is(err, organisation.ErrInviteUnknown) {
		t.Fatalf("second use = %v, want organisation.ErrInviteUnknown", err)
	}
	if err := st.IssueInvite("vsk", organisation.RoleMember, "alice", organisation.InviteDigest("late"), orgNow().Add(time.Minute), orgNow()); err != nil {
		t.Fatal(err)
	}
	if _, _, err := st.AcceptInvite(organisation.InviteDigest("late"), "carol", orgNow().Add(2*time.Minute)); !errors.Is(err, organisation.ErrInviteExpired) {
		t.Fatalf("expired use = %v, want organisation.ErrInviteExpired", err)
	}
	if _, member := st.OrgRoleOf("vsk", "carol"); member {
		t.Fatal("an expired invitation made the person a member")
	}
}

func TestTheStateKeepsOnlyTheDigestOfAToken(t *testing.T) {
	st := newOrgState(t)
	if err := st.CreateOrg("vsk", "alice"); err != nil {
		t.Fatal(err)
	}
	if err := st.IssueInvite("vsk", organisation.RoleMember, "alice", organisation.InviteDigest("secret-token"), orgNow().Add(time.Hour), orgNow()); err != nil {
		t.Fatal(err)
	}
	if st.OrgInvites[0].Digest == "secret-token" || st.OrgInvites[0].Digest != organisation.InviteDigest("secret-token") {
		t.Fatalf("stored invite digest %q does not hash the token", st.OrgInvites[0].Digest)
	}
}

func TestTheLastAdminCannotLeaveWhileMembersRemain(t *testing.T) {
	st := newOrgState(t)
	if err := st.CreateOrg("vsk", "alice"); err != nil {
		t.Fatal(err)
	}
	if err := st.IssueInvite("vsk", organisation.RoleMember, "alice", organisation.InviteDigest("t"), orgNow().Add(time.Hour), orgNow()); err != nil {
		t.Fatal(err)
	}
	if _, _, err := st.AcceptInvite(organisation.InviteDigest("t"), "bob", orgNow()); err != nil {
		t.Fatal(err)
	}
	if err := st.LeaveOrg("vsk", "alice", false); !errors.Is(err, organisation.ErrLastAdmin) {
		t.Fatalf("last admin leaving = %v, want organisation.ErrLastAdmin", err)
	}
	if err := st.LeaveOrg("vsk", "bob", false); err != nil {
		t.Fatal(err)
	}
	if got := st.OrgsOf("bob"); len(got) != 0 {
		t.Fatalf("bob still belongs to %v after leaving", got)
	}
}

func TestTheLastMemberLeavesAndTheEmptyOrganisationIsDropped(t *testing.T) {
	st := newOrgState(t)
	if err := st.CreateOrg("vsk", "alice"); err != nil {
		t.Fatal(err)
	}
	if err := st.IssueInvite("vsk", organisation.RoleMember, "alice", organisation.InviteDigest("pending"), orgNow().Add(time.Hour), orgNow()); err != nil {
		t.Fatal(err)
	}
	if err := st.LeaveOrg("vsk", "alice", false); err != nil {
		t.Fatalf("sole member leaving = %v, want nil", err)
	}
	if _, found := st.FindOrg("vsk"); found {
		t.Fatal("the organisation survives its last member")
	}
	if len(st.OrgInvites) != 0 {
		t.Fatalf("invitations of the dropped organisation remain: %v", st.OrgInvites)
	}
}

func TestTheLastMemberCannotLeaveAnOrganisationThatOwnsAConnection(t *testing.T) {
	st := newOrgState(t)
	if err := st.CreateOrg("vsk", "alice"); err != nil {
		t.Fatal(err)
	}
	if err := st.AttachConnection("chatnet:vsk", "chatnet", "alice", true); err != nil {
		t.Fatal(err)
	}
	if err := st.MoveConnectionToOrg("chatnet:vsk", "vsk"); err != nil {
		t.Fatal(err)
	}
	if err := st.LeaveOrg("vsk", "alice", false); !errors.Is(err, organisation.ErrOwnsConnections) {
		t.Fatalf("leave = %v, want organisation.ErrOwnsConnections", err)
	}
	if _, found := st.FindOrg("vsk"); !found {
		t.Fatal("the organisation was dropped while it still owned a connection")
	}
	if _, member := st.OrgRoleOf("vsk", "alice"); !member {
		t.Fatal("alice left despite the refusal")
	}
}

func TestRemovingAMemberKeepsTheLastAdmin(t *testing.T) {
	st := newOrgState(t)
	if err := st.CreateOrg("vsk", "alice"); err != nil {
		t.Fatal(err)
	}
	if err := st.IssueInvite("vsk", organisation.RoleMember, "alice", organisation.InviteDigest("m"), orgNow().Add(time.Hour), orgNow()); err != nil {
		t.Fatal(err)
	}
	if _, _, err := st.AcceptInvite(organisation.InviteDigest("m"), "bob", orgNow()); err != nil {
		t.Fatal(err)
	}
	if err := st.RemoveOrgMember("vsk", "bob"); err != nil {
		t.Fatalf("remove member = %v, want nil", err)
	}
	if _, member := st.OrgRoleOf("vsk", "bob"); member {
		t.Fatal("bob is still a member after removal")
	}
	if err := st.RemoveOrgMember("vsk", "alice"); !errors.Is(err, organisation.ErrLastAdmin) {
		t.Fatalf("remove the last admin = %v, want organisation.ErrLastAdmin", err)
	}
	if err := st.RemoveOrgMember("vsk", "carol"); !errors.Is(err, organisation.ErrNotMember) {
		t.Fatalf("remove a stranger = %v, want organisation.ErrNotMember", err)
	}
}

func TestMovingAConnectionKeepsItsSharesAndGivesTheOrgTheRights(t *testing.T) {
	st := newOrgState(t)
	if err := st.CreateOrg("vsk", "alice"); err != nil {
		t.Fatal(err)
	}
	if err := st.AttachConnection("chatnet:vsk", "chatnet", "alice", true); err != nil {
		t.Fatal(err)
	}
	if err := st.IssueInvite("vsk", organisation.RoleMember, "alice", organisation.InviteDigest("m"), orgNow().Add(time.Hour), orgNow()); err != nil {
		t.Fatal(err)
	}
	if _, _, err := st.AcceptInvite(organisation.InviteDigest("m"), "bob", orgNow()); err != nil {
		t.Fatal(err)
	}
	if err := st.MoveConnectionToOrg("chatnet:vsk", "vsk"); err != nil {
		t.Fatal(err)
	}
	if err := st.MoveConnectionToOrg("chatnet:vsk", "vsk"); !errors.Is(err, organisation.ErrAlreadyOwns) {
		t.Fatalf("second move = %v, want organisation.ErrAlreadyOwns", err)
	}
	if owner := st.ConnectionOwner("chatnet:vsk"); owner != organisation.Owner("vsk") {
		t.Fatalf("owner = %q, want the org", owner)
	}
	if !st.RightOn("chatnet:vsk", "bob").Holds || !st.RightOn("chatnet:vsk", "alice").Manages || st.RightOn("chatnet:vsk", "bob").Manages {
		t.Fatal("org members should use the connection, only admins should manage it")
	}
	if approvers := st.ConnectionApprovers("chatnet:vsk"); len(approvers) != 1 || approvers[0] != "alice" {
		t.Fatalf("approvers = %v, want the admin alice", approvers)
	}
}

func TestAConnectionOfNoOrgFallsBackToTheLocalPersonWhenTheOrgHasNoAdmin(t *testing.T) {
	st := newOrgState(t)
	if err := st.CreateOrg("vsk", "alice"); err != nil {
		t.Fatal(err)
	}
	if err := st.AttachConnection("chatnet:vsk", "chatnet", "alice", false); err != nil {
		t.Fatal(err)
	}
	if err := st.MoveConnectionToOrg("chatnet:vsk", "vsk"); err != nil {
		t.Fatal(err)
	}
	st.Orgs[0].Members = nil
	if approvers := st.ConnectionApprovers("chatnet:vsk"); len(approvers) != 1 || approvers[0] != authz.LocalPersonID {
		t.Fatalf("approvers without an admin = %v, want the local person", approvers)
	}
}
