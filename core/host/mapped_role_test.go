package host

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/gateway"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/organisation"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const chatnetGroup = "chatnet-role:1"

func mappingHub(t *testing.T) (*hub, *state.State) {
	t.Helper()
	st, err := state.LoadState(filepath.Join(t.TempDir(), "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	return testHub(t, hubNeeds{store: st}), st
}

func roleOfHub(t *testing.T, h *hub, principal authz.Principal) authz.Holder {
	t.Helper()
	holder, err := h.door.gate().HolderOf(principal)
	if err != nil {
		t.Fatal(err)
	}
	return holder
}

func unlinkedOf(t *testing.T, h *hub, principal authz.Principal) bool {
	t.Helper()
	unlinked, err := h.door.gate().Unlinked(principal)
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
	if err := st.AddPerson(organisation.Person{ID: "alice", Name: "Alice"}); err != nil {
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
	if got := unlinkedOf(t, h, authz.Principal{ID: "chat:9", Groups: []string{chatnetGroup}}); got {
		t.Fatal("a mapped unlinked identity was refused as unlinked")
	}
	if got := unlinkedOf(t, h, authz.Principal{ID: "chat:8"}); !got {
		t.Fatal("an unmapped unlinked identity was admitted")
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
	got := authz.PrincipalFrom(ctx)
	if got.ID != "chat:9" || len(got.Groups) != 1 || got.Groups[0] != chatnetGroup {
		t.Fatalf("PrincipalFrom = %+v, want chat:9 carrying %s", got, chatnetGroup)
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
	if got := authz.PrincipalFrom(ctx); len(got.Groups) != 0 {
		t.Fatalf("a claimed reserved identity kept its groups: %+v", got)
	}
}

func TestMappedIdentityStaysOutOfAnotherPersonsSession(t *testing.T) {
	st := authzState(t, []state.Session{{Name: "revue", Person: "sam"}, {Name: "accueil"}}, nil)
	linkedGateway(t, st, "owner")
	if err := st.SetRoleMapping(chatnetGroup, "member"); err != nil {
		t.Fatal(err)
	}
	h := authzHub(t, st, []string{"session", "send"})
	ctx := contracts.WithPrincipalGroups(contracts.WithPrincipal(context.Background(), "chat:9"), []string{chatnetGroup})
	err := h.Send(ctx, "revue", gateway.Inbound{Text: "salut"})
	if err == nil || errors.Is(err, gateway.ErrNoSession) {
		t.Fatalf("a mapped identity wrote into sam's session: %v", err)
	}
	if err := h.Send(ctx, "accueil", gateway.Inbound{Text: "salut"}); err != nil && !errors.Is(err, gateway.ErrNoSession) {
		t.Fatalf("a mapped identity was refused a session nobody holds: %v", err)
	}
}
