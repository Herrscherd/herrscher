package host

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const chatnetGroup = "chatnet-role:1"

func mappingHub(t *testing.T) (*hub, *state.State) {
	t.Helper()
	st, err := state.LoadState(filepath.Join(t.TempDir(), "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	return &hub{st: st}, st
}

func TestRoleMapAddStoresTheMappingAndListShowsIt(t *testing.T) {
	reg, st := roleRegistry(t)
	if _, err := cli.Plain(reg.Dispatch(context.Background(), []string{"role", "map", "add", chatnetGroup, "member"})); err != nil {
		t.Fatal(err)
	}
	if got := st.RoleMappingTable()[chatnetGroup]; got != "member" {
		t.Fatalf("the mapping stored %q, want member", got)
	}
	list, err := cli.Plain(reg.Dispatch(context.Background(), []string{"role", "map", "list"}))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(list, chatnetGroup) || !strings.Contains(list, "member") {
		t.Fatalf("list %q does not show the mapping", list)
	}
}

func TestRoleMapListSaysWhenNothingIsMapped(t *testing.T) {
	reg, _ := roleRegistry(t)
	out, err := cli.Plain(reg.Dispatch(context.Background(), []string{"role", "map", "list"}))
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(out) == "" {
		t.Fatal("an empty mapping list must say so")
	}
}

func TestRoleMapRefusesOwnerAndLeavesTheTableAlone(t *testing.T) {
	reg, st := roleRegistry(t)
	_, err := reg.Dispatch(context.Background(), []string{"role", "map", "add", chatnetGroup, "owner"})
	if err == nil {
		t.Fatal("a group must never be mapped to owner")
	}
	if len(st.RoleMappingTable()) != 0 {
		t.Fatalf("a refused mapping was stored: %v", st.RoleMappingTable())
	}
}

func TestRoleMapRefusesOperatorSinceAGroupIsNotAPerson(t *testing.T) {
	reg, st := roleRegistry(t)
	if _, err := reg.Dispatch(context.Background(), []string{"role", "map", "add", chatnetGroup, "operator"}); err == nil {
		t.Fatal("a group must never be mapped to operator")
	}
	if len(st.RoleMappingTable()) != 0 {
		t.Fatal("a refused operator mapping was stored")
	}
}

func TestRoleMapRefusesARoleNobodyDefines(t *testing.T) {
	reg, st := roleRegistry(t)
	if _, err := reg.Dispatch(context.Background(), []string{"role", "map", "add", chatnetGroup, "archduke"}); err == nil {
		t.Fatal("an unknown role must be refused")
	}
	if len(st.RoleMappingTable()) != 0 {
		t.Fatal("an unknown role was stored")
	}
}

func TestRoleMapAddWithoutGroupSaysWhatToType(t *testing.T) {
	reg, _ := roleRegistry(t)
	_, err := reg.Dispatch(context.Background(), []string{"role", "map", "add"})
	if err == nil {
		t.Fatal("a mapping without a group must be refused")
	}
	if !strings.Contains(err.Error(), "role map add") {
		t.Fatalf("refusal %q does not say what to type", err)
	}
}

func TestRoleMapRemoveDropsTheMappingAndReportsAnAbsentOne(t *testing.T) {
	reg, st := roleRegistry(t)
	if err := st.SetRoleMapping(chatnetGroup, "member"); err != nil {
		t.Fatal(err)
	}
	if _, err := cli.Plain(reg.Dispatch(context.Background(), []string{"role", "map", "remove", chatnetGroup})); err != nil {
		t.Fatal(err)
	}
	if len(st.RoleMappingTable()) != 0 {
		t.Fatal("remove left the mapping in place")
	}
	if _, err := reg.Dispatch(context.Background(), []string{"role", "map", "remove", chatnetGroup}); err == nil {
		t.Fatal("removing a group that maps to nothing must say so")
	}
}

func TestRoleMapAuthorityIsOwnerAndOperatorOnly(t *testing.T) {
	for _, path := range [][]string{{"role", "map", "add"}, {"role", "map", "remove"}, {"role", "map", "list"}} {
		req := authz.Request{Path: path}
		for role, want := range map[authz.Holder]bool{
			authz.Human(authz.RoleOwner):    true,
			authz.Human(authz.RoleOperator): true,
			authz.Human(authz.RoleMember):   false,
			authz.Human(authz.RoleViewer):   false,
			authz.Agent():                   false,
			authz.Steward():                 false,
			authz.Human(authz.RoleNone):     false,
		} {
			if got, _ := authz.Decide(req, role); got != want {
				t.Fatalf("%v: role %s allowed=%v, want %v", path, role, got, want)
			}
		}
	}
}

func roleOfHub(t *testing.T, h *hub, principal authz.Principal) authz.Holder {
	t.Helper()
	holder, err := h.holderOf(principal)
	if err != nil {
		t.Fatal(err)
	}
	return holder
}

func unlinkedOf(t *testing.T, h *hub, principal authz.Principal) string {
	t.Helper()
	unlinked, err := h.unlinkedIdentity(principal)
	if err != nil {
		t.Fatal(err)
	}
	return unlinked
}

func TestMappedRoleGivesAnUnlinkedIdentityItsRole(t *testing.T) {
	h, st := mappingHub(t)
	if err := st.SetRoleMapping(chatnetGroup, "member"); err != nil {
		t.Fatal(err)
	}
	got := roleOfHub(t, h, authz.Principal{ID: "chat:9", Groups: []string{chatnetGroup}})
	if got != authz.Human(authz.RoleMember) {
		t.Fatalf("an unlinked identity in the mapped group got %s, want member", got)
	}
}

func TestMappedRoleTakesTheHighestOfTheGroupsAnIdentityCarries(t *testing.T) {
	h, st := mappingHub(t)
	if err := st.SetRoleMapping(chatnetGroup, "viewer"); err != nil {
		t.Fatal(err)
	}
	if err := st.SetRoleMapping("chatnet-role:2", "member"); err != nil {
		t.Fatal(err)
	}
	got := roleOfHub(t, h, authz.Principal{ID: "chat:9", Groups: []string{chatnetGroup, "chatnet-role:2"}})
	if got != authz.Human(authz.RoleMember) {
		t.Fatalf("got %s, want the highest mapped role member", got)
	}
}

func TestLinkedPersonIgnoresTheMapping(t *testing.T) {
	h, st := mappingHub(t)
	if _, err := st.SetRole("chat:1", "owner", ""); err != nil {
		t.Fatal(err)
	}
	if err := st.AddPerson(state.Person{ID: "alice", Name: "Alice"}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.LinkIdentities("alice", []string{"chat:9"}); err != nil {
		t.Fatal(err)
	}
	if err := st.SetRoleMapping(chatnetGroup, "member"); err != nil {
		t.Fatal(err)
	}
	got := roleOfHub(t, h, authz.Principal{ID: "chat:9", Groups: []string{chatnetGroup}})
	if got == authz.Human(authz.RoleMember) {
		t.Fatal("a linked person took the mapped role: the mapping must not apply to a linked identity")
	}
}

func TestMappedUnlinkedIdentityIsAdmittedAndAnUnmappedOneIsNot(t *testing.T) {
	h, st := mappingHub(t)
	if err := st.SetRoleMapping(chatnetGroup, "member"); err != nil {
		t.Fatal(err)
	}
	if got := unlinkedOf(t, h, authz.Principal{ID: "chat:9", Groups: []string{chatnetGroup}}); got != "" {
		t.Fatalf("a mapped unlinked identity was refused as unlinked: %q", got)
	}
	if got := unlinkedOf(t, h, authz.Principal{ID: "chat:8"}); got != "chat:8" {
		t.Fatalf("an unmapped unlinked identity was admitted: %q", got)
	}
}

func TestPrincipalWithoutGroupsKeepsItsCurrentRole(t *testing.T) {
	h, st := mappingHub(t)
	if _, err := st.SetRole("chat:1", "owner", ""); err != nil {
		t.Fatal(err)
	}
	if err := st.SetRoleMapping(chatnetGroup, "member"); err != nil {
		t.Fatal(err)
	}
	if got := roleOfHub(t, h, authz.Principal{ID: "chat:9"}); got != authz.Human(authz.RoleViewer) {
		t.Fatalf("an identity with no groups got %s, want viewer as before the mapping", got)
	}
}

func TestNoTableNoGroupsStillAllowsEverything(t *testing.T) {
	h, _ := mappingHub(t)
	if got := roleOfHub(t, h, authz.Principal{ID: "chat:9"}); got != authz.Human(authz.RoleNone) {
		t.Fatalf("an empty install got %s, want none", got)
	}
}

func TestPrincipalOfCarriesTheGatewayGroups(t *testing.T) {
	ctx := contracts.WithPrincipal(context.Background(), "chat:9")
	ctx = contracts.WithPrincipalGroups(ctx, []string{chatnetGroup})
	got := principalOf(ctx)
	if got.ID != "chat:9" || len(got.Groups) != 1 || got.Groups[0] != chatnetGroup {
		t.Fatalf("principalOf = %+v, want chat:9 carrying %s", got, chatnetGroup)
	}
}

func TestStateWithoutRoleMappingsLoadsWithNone(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	raw := `{"roles":{"chat:1":{"role":"owner"}}}`
	if err := os.WriteFile(path, []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}
	st, err := state.LoadState(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(st.RoleMappingTable()) != 0 {
		t.Fatal("a state without mappings gained mappings out of nowhere")
	}
	if st.RoleNames()["chat:1"] != "owner" {
		t.Fatal("a state without mappings lost its roles")
	}
}

func TestExplicitRoleOutranksALowerMappedRole(t *testing.T) {
	h, st := mappingHub(t)
	if _, err := st.SetRole("chat:9", "operator", ""); err != nil {
		t.Fatal(err)
	}
	if err := st.SetRoleMapping(chatnetGroup, "viewer"); err != nil {
		t.Fatal(err)
	}
	if got := roleOfHub(t, h, authz.Principal{ID: "chat:9", Groups: []string{chatnetGroup}}); got != authz.Human(authz.RoleOperator) {
		t.Fatalf("got %s, want the explicit operator role kept over the mapped viewer", got)
	}
}

func TestReservedIdentityLosesItsGroups(t *testing.T) {
	ctx := contracts.WithPrincipal(context.Background(), authz.LocalPrincipal)
	ctx = contracts.WithPrincipalGroups(ctx, []string{chatnetGroup})
	if got := principalOf(ctx); len(got.Groups) != 0 {
		t.Fatalf("a claimed reserved identity kept its groups: %+v", got)
	}
}

func TestMappedIdentityStaysOutOfAnotherPersonsSession(t *testing.T) {
	st := authzState(t, []state.Session{{Name: "revue", Person: "sam"}, {Name: "accueil"}}, nil)
	linkedGateway(t, st, "owner")
	if err := st.SetRoleMapping(chatnetGroup, "member"); err != nil {
		t.Fatal(err)
	}
	h := chatHub(t, st, []string{"session", "send"})
	ctx := contracts.WithPrincipalGroups(contracts.WithPrincipal(context.Background(), "chat:9"), []string{chatnetGroup})
	err := h.Send(ctx, "revue", contracts.Inbound{Text: "salut"})
	if err == nil || errors.Is(err, contracts.ErrNoSession) {
		t.Fatalf("a mapped identity wrote into sam's session: %v", err)
	}
	if err := h.Send(ctx, "accueil", contracts.Inbound{Text: "salut"}); err != nil && !errors.Is(err, contracts.ErrNoSession) {
		t.Fatalf("a mapped identity was refused a session nobody holds: %v", err)
	}
}
