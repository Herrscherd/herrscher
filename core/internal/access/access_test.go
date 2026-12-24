package access_test

import (
	"errors"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/access"
	"github.com/Herrscherd/herrscher/core/internal/authz"
)

type memoryRoles map[string]access.Assignment

func (m memoryRoles) Assignments() map[string]access.Assignment { return m }

func (m memoryRoles) Assign(principal string, assignment access.Assignment) error {
	m[principal] = assignment
	return nil
}

func (m memoryRoles) Withdraw(principal string) (bool, error) {
	_, held := m[principal]
	delete(m, principal)
	return held, nil
}

func TestOnlyTheFirstRoleOfAPersonIsReportedAsTheFirst(t *testing.T) {
	roles := access.NewRoles(make(memoryRoles))
	for _, granted := range []struct {
		principal, role string
		first           bool
	}{
		{"session:review", "steward", false},
		{"chat:1", "owner", true},
		{"chat:2", "viewer", false},
	} {
		first, err := roles.Grant(granted.principal, access.Assignment{Role: granted.role})
		if err != nil || first != granted.first {
			t.Fatalf("grant to %s = %t, %v, want %t", granted.principal, first, err, granted.first)
		}
	}
}

func TestOnlyTheLastRoleOfAPersonIsReportedAsTheLast(t *testing.T) {
	roles := access.NewRoles(memoryRoles{"session:review": {Role: "steward"}, "chat:1": {Role: "owner"}, "chat:2": {Role: "viewer"}})
	for _, revoked := range []struct {
		principal string
		last      bool
	}{{"chat:2", false}, {"chat:1", true}, {"session:review", false}} {
		last, err := roles.Revoke(revoked.principal)
		if err != nil || last != revoked.last {
			t.Fatalf("revoke of %s = %t, %v, want %t", revoked.principal, last, err, revoked.last)
		}
	}
}

func TestARefusedGrantLeavesTheBookAlone(t *testing.T) {
	for _, asked := range []struct {
		principal, role string
		refusal         access.Refusal
	}{
		{"", "owner", access.RefusedNoPrincipal},
		{"local", "owner", access.RefusedLocal},
		{"chat:1", "", access.RefusedNoRole},
		{"chat:1", "archduke", access.RefusedUnknownRole},
		{"chat:1", "agent", access.RefusedUnknownRole},
		{"session:review", "", access.RefusedNoRole},
		{"session:review", "owner", access.RefusedSessionRole},
	} {
		book := make(memoryRoles)
		_, err := access.NewRoles(book).Grant(asked.principal, access.Assignment{Role: asked.role})
		refused, ok := errors.AsType[*access.RefusedError](err)
		if !ok || refused.Refusal != asked.refusal || len(book) != 0 {
			t.Fatalf("grant of %q to %s = %v, book %v, want the refusal %d and nothing stored", asked.role, asked.principal, err, book, asked.refusal)
		}
	}
}

func TestABookThatHoldsAnUnknownRoleStopsAGrantBeforeItIsStored(t *testing.T) {
	book := memoryRoles{"chat:1": {Role: "archduke"}}
	if _, err := access.NewRoles(book).Grant("chat:2", access.Assignment{Role: "viewer"}); !errors.Is(err, authz.ErrUnknownRole) || len(book) != 1 {
		t.Fatalf("grant over a broken book = %v, book %v, want ErrUnknownRole and nothing stored", err, book)
	}
}
