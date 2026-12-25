package accesscmd_test

import (
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/access"
	"github.com/Herrscherd/herrscher/core/internal/access/accesscmd"
	"github.com/Herrscherd/herrscher/core/internal/authz"
)

type memoryBooks struct {
	assignments map[string]access.Assignment
	mappings    map[string]string
}

func (b *memoryBooks) Assignments() map[string]access.Assignment { return b.assignments }

func (b *memoryBooks) Assign(principal string, assignment access.Assignment) error {
	b.assignments[principal] = assignment
	return nil
}

func (b *memoryBooks) Withdraw(principal string) (bool, error) {
	_, held := b.assignments[principal]
	delete(b.assignments, principal)
	return held, nil
}

func (b *memoryBooks) RoleMappingTable() map[string]string { return b.mappings }

func (b *memoryBooks) SetRoleMapping(group, role string) error {
	b.mappings[group] = role
	return nil
}

func (b *memoryBooks) RemoveRoleMapping(group string) (bool, error) {
	_, mapped := b.mappings[group]
	delete(b.mappings, group)
	return mapped, nil
}

func roleRegistry(t *testing.T) (*cli.Registry, *memoryBooks) {
	t.Helper()
	return roleRegistryIn(t, i18n.English)
}

func roleRegistryIn(t *testing.T, lang i18n.Language) (*cli.Registry, *memoryBooks) {
	t.Helper()
	books := &memoryBooks{assignments: make(map[string]access.Assignment), mappings: make(map[string]string)}
	reg := cli.NewRegistry(clitext.NewMessages())
	needs := accesscmd.Needs{
		Roles:    access.NewRoles(books),
		Mappings: access.NewMappings(books),
		Messages: clitext.NewMessages(),
		Language: func() i18n.Language { return lang },
		Verbs:    func() []authz.Verb { return reg.Index().Verbs() },
	}
	if err := accesscmd.Mount(reg, needs); err != nil {
		t.Fatal(err)
	}
	return reg, books
}

func said(t *testing.T, reg *cli.Registry, argv []string) (string, error) {
	t.Helper()
	result, err := reg.Dispatch(t.Context(), argv)
	return cli.Render(clitext.NewMessages(), result, err, reg.WantsJSON(argv), i18n.English)
}
