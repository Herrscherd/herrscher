package accesscmd_test

import (
	"strings"
	"testing"
)

const chatnetGroup = "chatnet-role:1"

func TestRoleMapAddStoresTheMappingAndListShowsIt(t *testing.T) {
	reg, books := roleRegistry(t)
	if _, err := said(t, reg, []string{"role", "map", "add", chatnetGroup, "member"}); err != nil {
		t.Fatal(err)
	}
	if got := books.mappings[chatnetGroup]; got != "member" {
		t.Fatalf("the mapping stored %q, want member", got)
	}
	list, err := said(t, reg, []string{"role", "map", "list"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(list, chatnetGroup) || !strings.Contains(list, "member") {
		t.Fatalf("list %q does not show the mapping", list)
	}
}

func TestRoleMapListSaysWhenNothingIsMapped(t *testing.T) {
	reg, _ := roleRegistry(t)
	out, err := said(t, reg, []string{"role", "map", "list"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(out) == "" {
		t.Fatal("an empty mapping list must say so")
	}
}

func TestRoleMapRefusesOwnerAndLeavesTheTableAlone(t *testing.T) {
	reg, books := roleRegistry(t)
	_, err := reg.Dispatch(t.Context(), []string{"role", "map", "add", chatnetGroup, "owner"})
	if err == nil {
		t.Fatal("a group must never be mapped to owner")
	}
	if len(books.mappings) != 0 {
		t.Fatalf("a refused mapping was stored: %v", books.mappings)
	}
}

func TestRoleMapRefusesOperatorSinceAGroupIsNotAPerson(t *testing.T) {
	reg, books := roleRegistry(t)
	if _, err := reg.Dispatch(t.Context(), []string{"role", "map", "add", chatnetGroup, "operator"}); err == nil {
		t.Fatal("a group must never be mapped to operator")
	}
	if len(books.mappings) != 0 {
		t.Fatal("a refused operator mapping was stored")
	}
}

func TestRoleMapRefusesARoleNobodyDefines(t *testing.T) {
	reg, books := roleRegistry(t)
	if _, err := reg.Dispatch(t.Context(), []string{"role", "map", "add", chatnetGroup, "archduke"}); err == nil {
		t.Fatal("an unknown role must be refused")
	}
	if len(books.mappings) != 0 {
		t.Fatal("an unknown role was stored")
	}
}

func TestRoleMapAddWithoutGroupSaysWhatToType(t *testing.T) {
	reg, _ := roleRegistry(t)
	_, err := reg.Dispatch(t.Context(), []string{"role", "map", "add"})
	if err == nil {
		t.Fatal("a mapping without a group must be refused")
	}
	if !strings.Contains(err.Error(), "role map add") {
		t.Fatalf("refusal %q does not say what to type", err)
	}
}

func TestRoleMapRemoveDropsTheMappingAndReportsAnAbsentOne(t *testing.T) {
	reg, books := roleRegistry(t)
	if err := books.SetRoleMapping(chatnetGroup, "member"); err != nil {
		t.Fatal(err)
	}
	if _, err := said(t, reg, []string{"role", "map", "remove", chatnetGroup}); err != nil {
		t.Fatal(err)
	}
	if len(books.mappings) != 0 {
		t.Fatal("remove left the mapping in place")
	}
	if _, err := reg.Dispatch(t.Context(), []string{"role", "map", "remove", chatnetGroup}); err == nil {
		t.Fatal("removing a group that maps to nothing must say so")
	}
}
