package accessview

import "github.com/Herrscherd/herrscher/core/internal/authz"

// Assignments returns the role each principal was given.
func (p People) Assignments() (map[string]authz.Holder, error) {
	if p.store == nil {
		return make(map[string]authz.Holder), nil
	}
	return authz.ParseAssignments(p.store.RoleNames())
}

// Mappings returns the role each group gives.
func (p People) Mappings() (map[string]authz.Role, error) {
	if p.store == nil {
		return make(map[string]authz.Role), nil
	}
	return authz.ParseMappings(p.store.RoleMappingTable())
}

// Holder returns the role a principal was given, whatever its groups give.
func (p People) Holder(principal authz.Principal) (authz.Holder, error) {
	assignments, err := p.Assignments()
	if err != nil {
		return authz.Holder{}, err
	}
	return authz.HolderOf(principal, assignments), nil
}

// Owns reports whether a principal is an owner of the instance.
func (p People) Owns(principal authz.Principal) (bool, error) {
	holder, err := p.Holder(principal)
	return holder == authz.Human(authz.RoleOwner), err
}

// Operates reports whether a principal is an operator of the instance, or its owner.
func (p People) Operates(principal authz.Principal) (bool, error) {
	holder, err := p.Holder(principal)
	if err != nil {
		return false, err
	}
	return holder == authz.Human(authz.RoleOwner) || holder == authz.Human(authz.RoleOperator), nil
}
