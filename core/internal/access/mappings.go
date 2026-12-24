package access

import "github.com/Herrscherd/herrscher/core/internal/authz"

// MappingBook keeps the role each group gives.
type MappingBook interface {
	RoleMappingTable() map[string]string
	SetRoleMapping(group, role string) error
	RemoveRoleMapping(group string) (bool, error)
}

// Mappings decides the role that belonging to a group gives.
type Mappings struct {
	book MappingBook
}

// NewMappings returns the mappings kept in book.
func NewMappings(book MappingBook) *Mappings {
	return &Mappings{book: book}
}

// Table returns the role each group gives.
func (m *Mappings) Table() map[string]string {
	return m.book.RoleMappingTable()
}

// Add makes group give role.
func (m *Mappings) Add(group, role string) error {
	switch {
	case group == "":
		return refuse(RefusedNoGroup, group)
	case role == authz.RoleOwner.String():
		return refuse(RefusedOwnerMapping, group)
	case !mappable(role):
		return offer(RefusedMappedRole, role, authz.MappableRoles())
	}
	return m.book.SetRoleMapping(group, role)
}

// Remove makes group give no role.
func (m *Mappings) Remove(group string) error {
	if group == "" {
		return refuse(RefusedNoGroup, group)
	}
	removed, err := m.book.RemoveRoleMapping(group)
	if err != nil {
		return err
	}
	if !removed {
		return refuse(RefusedNotMapped, group)
	}
	return nil
}

func mappable(name string) bool {
	role, err := authz.ParseRole(name)
	return err == nil && authz.MappableRole(role)
}
