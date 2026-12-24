package projects

import (
	"fmt"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/authz"
)

// Visibility says who may see a project or an element of a project beyond the reach of its members.
type Visibility string

const (
	// VisibilityPrivate shows the project or element to its admins only.
	VisibilityPrivate Visibility = "private"
	// VisibilityProject shows the project or element to every member.
	VisibilityProject Visibility = "project"
	// VisibilityOrg shows the project or element to the members of the organisations it holds, and to its direct members.
	VisibilityOrg Visibility = "org"
	// VisibilityPublic shows the project to anyone who asks, and an element to whoever holds its link.
	VisibilityPublic Visibility = "public"
)

// Visibilities lists every visibility, from the most restricted to the most open.
func Visibilities() []Visibility {
	return []Visibility{VisibilityPrivate, VisibilityProject, VisibilityOrg, VisibilityPublic}
}

// ParseVisibility reads a visibility word, one of the values of Visibilities.
func ParseVisibility(text string) (Visibility, error) {
	visibility, known := parseClosed(text, Visibilities())
	if !known {
		return "", fmt.Errorf("%w: %q", ErrUnknownVisibility, text)
	}
	return visibility, nil
}

// SetVisibility sets who may see the project beyond its members.
func (p *Project) SetVisibility(visibility Visibility, actor authz.Actor, now time.Time) error {
	if _, err := ParseVisibility(string(visibility)); err != nil {
		return err
	}
	p.Visibility = visibility
	p.record(now, actor, ActionVisibility, string(visibility), "")
	return nil
}

// VisibleTo reports whether a person may see the project, by its visibility.
func (p *Project) VisibleTo(person string, belongs InOrganisation) bool {
	if !p.Governed() {
		return true
	}
	role, member := p.RoleOf(person, belongs)
	switch p.Visibility {
	case VisibilityPublic:
		return true
	case VisibilityPrivate:
		return member && role == RoleAdmin
	case VisibilityProject, VisibilityOrg:
		return member
	}
	return member
}
