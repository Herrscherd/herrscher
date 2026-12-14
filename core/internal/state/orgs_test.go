package state

import (
	"errors"
	"path/filepath"
	"testing"
	"time"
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
		if err := st.AddPerson(Person{ID: person, Name: person}); err != nil {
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
	if role, ok := st.OrgRoleOf("vsk", "alice"); !ok || role != OrgRoleAdmin {
		t.Fatalf("creator holds (%q, %v), want admin", role, ok)
	}
	if err := st.CreateOrg("vsk", "bob"); !errors.Is(err, ErrOrgExists) {
		t.Fatalf("second create = %v, want ErrOrgExists", err)
	}
}

func TestAnOrgRoleCheckNamesTheRequiredRole(t *testing.T) {
	st := newOrgState(t)
	if err := st.CreateOrg("vsk", "alice"); err != nil {
		t.Fatal(err)
	}
	if err := st.IssueInvite("vsk", OrgRoleMember, "alice", InviteDigest("tok"), orgNow().Add(time.Hour), orgNow()); err != nil {
		t.Fatal(err)
	}
	if _, _, err := st.AcceptInvite(InviteDigest("tok"), "bob", orgNow()); err != nil {
		t.Fatal(err)
	}
	err := st.RequireOrgRole("vsk", "bob", OrgRoleAdmin)
	var roleErr *OrgRoleError
	if !errors.Is(err, ErrOrgRole) || !errors.As(err, &roleErr) || roleErr.Required != OrgRoleAdmin {
		t.Fatalf("member asking for admin = %v, want OrgRoleError naming admin", err)
	}
	if err := st.RequireOrgRole("vsk", "alice", OrgRoleMember); err != nil {
		t.Fatalf("admin passing a member check = %v", err)
	}
}

func TestAnUnknownOrgAndAStrangerGetTypedErrors(t *testing.T) {
	st := newOrgState(t)
	if err := st.RequireOrgRole("nope", "alice", OrgRoleMember); !errors.Is(err, ErrOrgUnknown) {
		t.Fatalf("unknown org = %v, want ErrOrgUnknown", err)
	}
	if err := st.CreateOrg("vsk", "alice"); err != nil {
		t.Fatal(err)
	}
	if err := st.RequireOrgRole("vsk", "bob", OrgRoleMember); !errors.Is(err, ErrOrgNotMember) {
		t.Fatalf("stranger = %v, want ErrOrgNotMember", err)
	}
}

func TestAnInviteIsSingleUseAndExpires(t *testing.T) {
	st := newOrgState(t)
	if err := st.CreateOrg("vsk", "alice"); err != nil {
		t.Fatal(err)
	}
	if err := st.IssueInvite("vsk", OrgRoleMember, "alice", InviteDigest("once"), orgNow().Add(time.Hour), orgNow()); err != nil {
		t.Fatal(err)
	}
	if _, _, err := st.AcceptInvite(InviteDigest("once"), "bob", orgNow()); err != nil {
		t.Fatal(err)
	}
	if _, _, err := st.AcceptInvite(InviteDigest("once"), "bob", orgNow()); !errors.Is(err, ErrInviteUnknown) {
		t.Fatalf("second use = %v, want ErrInviteUnknown", err)
	}
	if err := st.IssueInvite("vsk", OrgRoleMember, "alice", InviteDigest("late"), orgNow().Add(time.Minute), orgNow()); err != nil {
		t.Fatal(err)
	}
	if _, _, err := st.AcceptInvite(InviteDigest("late"), "carol", orgNow().Add(2*time.Minute)); !errors.Is(err, ErrInviteExpired) {
		t.Fatalf("expired use = %v, want ErrInviteExpired", err)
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
	if err := st.IssueInvite("vsk", OrgRoleMember, "alice", InviteDigest("secret-token"), orgNow().Add(time.Hour), orgNow()); err != nil {
		t.Fatal(err)
	}
	if st.OrgInvites[0].Digest == "secret-token" || st.OrgInvites[0].Digest != InviteDigest("secret-token") {
		t.Fatalf("stored invite digest %q does not hash the token", st.OrgInvites[0].Digest)
	}
}

func TestTheLastAdminCannotLeaveWhileMembersRemain(t *testing.T) {
	st := newOrgState(t)
	if err := st.CreateOrg("vsk", "alice"); err != nil {
		t.Fatal(err)
	}
	if err := st.IssueInvite("vsk", OrgRoleMember, "alice", InviteDigest("t"), orgNow().Add(time.Hour), orgNow()); err != nil {
		t.Fatal(err)
	}
	if _, _, err := st.AcceptInvite(InviteDigest("t"), "bob", orgNow()); err != nil {
		t.Fatal(err)
	}
	if err := st.LeaveOrg("vsk", "alice"); !errors.Is(err, ErrOrgLastAdmin) {
		t.Fatalf("last admin leaving = %v, want ErrOrgLastAdmin", err)
	}
	if err := st.LeaveOrg("vsk", "bob"); err != nil {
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
	if err := st.IssueInvite("vsk", OrgRoleMember, "alice", InviteDigest("pending"), orgNow().Add(time.Hour), orgNow()); err != nil {
		t.Fatal(err)
	}
	if err := st.LeaveOrg("vsk", "alice"); err != nil {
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
	if err := st.LeaveOrg("vsk", "alice"); !errors.Is(err, ErrOrgOwnsConnections) {
		t.Fatalf("leave = %v, want ErrOrgOwnsConnections", err)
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
	if err := st.IssueInvite("vsk", OrgRoleMember, "alice", InviteDigest("m"), orgNow().Add(time.Hour), orgNow()); err != nil {
		t.Fatal(err)
	}
	if _, _, err := st.AcceptInvite(InviteDigest("m"), "bob", orgNow()); err != nil {
		t.Fatal(err)
	}
	if err := st.RemoveOrgMember("vsk", "bob"); err != nil {
		t.Fatalf("remove member = %v, want nil", err)
	}
	if _, member := st.OrgRoleOf("vsk", "bob"); member {
		t.Fatal("bob is still a member after removal")
	}
	if err := st.RemoveOrgMember("vsk", "alice"); !errors.Is(err, ErrOrgLastAdmin) {
		t.Fatalf("remove the last admin = %v, want ErrOrgLastAdmin", err)
	}
	if err := st.RemoveOrgMember("vsk", "carol"); !errors.Is(err, ErrOrgNotMember) {
		t.Fatalf("remove a stranger = %v, want ErrOrgNotMember", err)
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
	if err := st.IssueInvite("vsk", OrgRoleMember, "alice", InviteDigest("m"), orgNow().Add(time.Hour), orgNow()); err != nil {
		t.Fatal(err)
	}
	if _, _, err := st.AcceptInvite(InviteDigest("m"), "bob", orgNow()); err != nil {
		t.Fatal(err)
	}
	if err := st.MoveConnectionToOrg("chatnet:vsk", "vsk"); err != nil {
		t.Fatal(err)
	}
	if err := st.MoveConnectionToOrg("chatnet:vsk", "vsk"); !errors.Is(err, ErrConnectionAlreadyInOrg) {
		t.Fatalf("second move = %v, want ErrConnectionAlreadyInOrg", err)
	}
	if owner := st.ConnectionOwner("chatnet:vsk"); owner != OrgOwner("vsk") {
		t.Fatalf("owner = %q, want the org", owner)
	}
	if !st.ConnectionHeldBy("chatnet:vsk", "bob") || !st.ConnectionManagedBy("chatnet:vsk", "alice") || st.ConnectionManagedBy("chatnet:vsk", "bob") {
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
	if approvers := st.ConnectionApprovers("chatnet:vsk"); len(approvers) != 1 || approvers[0] != LocalPersonID {
		t.Fatalf("approvers without an admin = %v, want the local person", approvers)
	}
}

func TestAnOldStateWithoutOrgsLoadsWithNone(t *testing.T) {
	path := writeRawState(t, map[string]any{"format": 1})
	st, err := LoadState(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := st.SnapshotOrgs(); len(got) != 0 {
		t.Fatalf("an old state holds organisations %+v", got)
	}
}
