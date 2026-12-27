package accessview

import (
	"github.com/Herrscherd/herrscher/core/internal/access"
	"github.com/Herrscherd/herrscher/core/internal/authz"
)

// Whois returns what the store knows of a principal. The local operator is the person the store holds for it.
func (p People) Whois(principal authz.Principal) (access.Identity, error) {
	holder, err := p.Holder(principal)
	if err != nil {
		return access.Identity{}, err
	}
	known := access.Identity{Role: holder.String(), Organisations: make([]string, 0)}
	known.Person = p.Acting(principal)
	if principal.ID == authz.LocalPrincipal {
		known.Person, _ = p.Linked(authz.LocalPrincipal)
	}
	if known.Person == "" {
		return known, nil
	}
	person, _ := p.store.FindPerson(known.Person)
	known.Name = person.Name
	known.Organisations = append(known.Organisations, p.store.OrgsOf(known.Person)...)
	return known, nil
}
