package projects

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"fmt"
	"slices"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/authz"
)

// ElementKind names what a project holds that can carry its own visibility.
type ElementKind string

const (
	// ElementRepo is a repository of the project.
	ElementRepo ElementKind = "repo"
	// ElementMemory is the memory a project files what its sessions write.
	ElementMemory ElementKind = "memory"
	// ElementSchedule is a schedule attached to the project.
	ElementSchedule ElementKind = "schedule"
	// ElementSession is a session attached to the project.
	ElementSession ElementKind = "session"
)

// ElementKinds lists every element kind a project can hold.
func ElementKinds() []ElementKind {
	return []ElementKind{ElementRepo, ElementMemory, ElementSchedule, ElementSession}
}

// ParseElementKind reads an element kind word, one of the values of ElementKinds.
func ParseElementKind(text string) (ElementKind, error) {
	kind, known := parseClosed(text, ElementKinds())
	if !known {
		return "", fmt.Errorf("%w: %q", ErrUnknownElementKind, text)
	}
	return kind, nil
}

// Element is one element of a project whose visibility differs from the start its kind gives. Token is the digest of the opaque link of a public element, empty otherwise.
type Element struct {
	Kind       ElementKind `json:"kind"`
	Ref        string      `json:"ref"`
	Visibility Visibility  `json:"visibility"`
	Token      string      `json:"token,omitempty"`
}

// DefaultElementVisibility is the visibility an element starts with, given its kind: repositories and memory follow the project, schedules and sessions stay private to its admins until shared.
func DefaultElementVisibility(kind ElementKind) Visibility {
	switch kind {
	case ElementRepo, ElementMemory:
		return VisibilityProject
	case ElementSchedule, ElementSession:
		return VisibilityPrivate
	}
	return VisibilityPrivate
}

// RequireElement reports a RepoNotInProjectError or ErrElementUnknown unless the project holds the element. reaches says whether a session or a schedule works on the project.
func (p *Project) RequireElement(kind ElementKind, ref string, reaches func(kind ElementKind, ref string) bool) error {
	switch kind {
	case ElementRepo:
		return p.RequireRepo(ref)
	case ElementMemory:
		if ref == p.Name {
			return nil
		}
	case ElementSession, ElementSchedule:
		if reaches(kind, ref) {
			return nil
		}
	}
	return fmt.Errorf("%w: %s %q in %q", ErrElementUnknown, kind, ref, p.Name)
}

// SetElementVisibility sets who may see one element of the project. A public element gets a fresh opaque token, and moving it to any other visibility revokes that token. It returns the token of the element, empty unless it is public.
func (p *Project) SetElementVisibility(kind ElementKind, ref string, visibility Visibility, actor authz.Actor, now time.Time) string {
	idx := p.elementIndex(kind, ref)
	if idx < 0 {
		p.Elements = append(p.Elements, Element{Kind: kind, Ref: ref})
		idx = len(p.Elements) - 1
	}
	var token, digest string
	if visibility == VisibilityPublic {
		token = "lnk_" + rand.Text()
		digest = tokenDigest(token)
	}
	p.Elements[idx].Visibility, p.Elements[idx].Token = visibility, digest
	p.record(now, actor, ActionElement, string(kind)+":"+ref+"="+string(visibility), "")
	return token
}

// ElementVisibility returns the visibility of one element of the project, or the start its kind gives when it has never been changed.
func (p *Project) ElementVisibility(kind ElementKind, ref string) Visibility {
	if idx := p.elementIndex(kind, ref); idx >= 0 {
		return p.Elements[idx].Visibility
	}
	return DefaultElementVisibility(kind)
}

// ElementVisibleTo reports whether a person may see one element of the project. A project with no member shows every element to everyone, except a private element to anyone but the local person. A public element is also shown to whoever holds its token.
func (p *Project) ElementVisibleTo(kind ElementKind, ref, person, token string, belongs InOrganisation) bool {
	visibility := p.ElementVisibility(kind, ref)
	if visibility == VisibilityPublic && p.opens(kind, ref, token) {
		return true
	}
	if !p.Governed() {
		return visibility != VisibilityPrivate || authz.PersonActor(person).IsLocal()
	}
	role, member := p.RoleOf(person, belongs)
	if !member {
		return false
	}
	return visibility != VisibilityPrivate || role == RoleAdmin
}

func (p *Project) opens(kind ElementKind, ref, token string) bool {
	idx := p.elementIndex(kind, ref)
	if idx < 0 || token == "" || p.Elements[idx].Token == "" {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(p.Elements[idx].Token), []byte(tokenDigest(token))) == 1
}

func (p *Project) elementIndex(kind ElementKind, ref string) int {
	return slices.IndexFunc(p.Elements, func(element Element) bool {
		return element.Kind == kind && element.Ref == ref
	})
}

func tokenDigest(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}
