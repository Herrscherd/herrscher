package organisation

import (
	"slices"
	"strings"

	"github.com/Herrscherd/herrscher/core/internal/authz"
)

// Person is someone the daemon acts for: sessions, approvals and identities belong to a person.
type Person struct {
	ID         string   `json:"id"`
	Name       string   `json:"name,omitempty"`
	Identities []string `json:"identities,omitempty"`
}

// Clone returns a copy that shares no identity with the person.
func (p Person) Clone() Person {
	return Person{ID: p.ID, Name: p.Name, Identities: slices.Clone(p.Identities)}
}

// Linked returns the person with the identities added, skipping those they already hold.
func (p Person) Linked(identities []string) Person {
	linked := p.Clone()
	for _, identity := range identities {
		if !slices.Contains(linked.Identities, identity) {
			linked.Identities = append(linked.Identities, identity)
		}
	}
	return linked
}

// ValidIdentity reports whether identity names a caller: the local one, or a kind and an id joined by a colon.
func ValidIdentity(identity string) bool {
	if identity == authz.LocalPrincipal {
		return true
	}
	kind, id, found := strings.Cut(identity, ":")
	return found && kind != "" && id != "" && !strings.ContainsAny(identity, " \t\n")
}
