package state

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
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

// ElementVisibility says who may see one element of a project. It is set per element and starts from the kind of the element.
type ElementVisibility string

const (
	// ElementPrivate shows the element to the admins of the project only.
	ElementPrivate ElementVisibility = "private"
	// ElementProject shows the element to every member of the project.
	ElementProject ElementVisibility = "project"
	// ElementOrg shows the element to the members of the organisations the project holds, and to its direct members.
	ElementOrg ElementVisibility = "org"
	// ElementPublicLink shows the element to anyone holding its link token, and to every member.
	ElementPublicLink ElementVisibility = "public-link"
)

// ProjectActionElement is the journal action of an element visibility change.
const ProjectActionElement = "element.visibility"

var (
	// ErrUnknownElementKind reports an element kind that is neither repo, memory, schedule nor session.
	ErrUnknownElementKind = errors.New("the element kind must be repo, memory, schedule or session")
	// ErrUnknownElementVisibility reports a visibility that is neither private, project, org nor public-link.
	ErrUnknownElementVisibility = errors.New("the element visibility must be private, project, org or public-link")
)

// ProjectElement is one element of a project whose visibility differs from the start its kind gives. Token is the opaque link of a public-link element, empty otherwise.
type ProjectElement struct {
	Kind       ElementKind       `json:"kind"`
	Ref        string            `json:"ref"`
	Visibility ElementVisibility `json:"visibility"`
	Token      string            `json:"token,omitempty"`
}

// ParseElementKind reads an element kind word: repo, memory, schedule or session.
func ParseElementKind(text string) (ElementKind, error) {
	kind := ElementKind(strings.ToLower(strings.TrimSpace(text)))
	switch kind {
	case ElementRepo, ElementMemory, ElementSchedule, ElementSession:
		return kind, nil
	}
	return "", fmt.Errorf("%w: %q", ErrUnknownElementKind, text)
}

// ParseElementVisibility reads an element visibility word: private, project, org or public-link.
func ParseElementVisibility(text string) (ElementVisibility, error) {
	visibility := ElementVisibility(strings.ToLower(strings.TrimSpace(text)))
	switch visibility {
	case ElementPrivate, ElementProject, ElementOrg, ElementPublicLink:
		return visibility, nil
	}
	return "", fmt.Errorf("%w: %q", ErrUnknownElementVisibility, text)
}

// DefaultElementVisibility is the visibility an element starts with, given its kind: repositories and memory follow the project, schedules and sessions stay private to its admins until shared.
func DefaultElementVisibility(kind ElementKind) ElementVisibility {
	switch kind {
	case ElementRepo, ElementMemory:
		return ElementProject
	case ElementSchedule, ElementSession:
		return ElementPrivate
	}
	return ElementPrivate
}

// SetProjectElementVisibility sets who may see one element of a project and journals the change under the name of actor. A public-link element gets a fresh opaque token, and moving it to any other visibility revokes that token. It returns the token of the element, empty unless it is public-link.
func (s *State) SetProjectElementVisibility(project string, kind ElementKind, ref string, visibility ElementVisibility, actor string, now time.Time) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := ParseElementKind(string(kind)); err != nil {
		return "", err
	}
	if _, err := ParseElementVisibility(string(visibility)); err != nil {
		return "", err
	}
	var token string
	err := s.changeProjectLocked(project, actor, func(target *Project) error {
		if kind == ElementRepo && !slices.Contains(target.Repos, ref) {
			return fmt.Errorf("%w: %q in %q", ErrRepoNotInProject, ref, project)
		}
		idx := elementIndex(target.Elements, kind, ref)
		if idx < 0 {
			target.Elements = append(target.Elements, ProjectElement{Kind: kind, Ref: ref})
			idx = len(target.Elements) - 1
		}
		element := &target.Elements[idx]
		element.Visibility = visibility
		element.Token = ""
		if visibility == ElementPublicLink {
			token = newElementToken()
			element.Token = tokenDigest(token)
		}
		recordProjectChange(target, now, actor, ProjectActionElement, string(kind)+":"+ref+"="+string(visibility), "")
		return nil
	})
	return token, err
}

// ProjectElementVisibility returns the visibility of one element of a project, or the start its kind gives when it has never been changed.
func (s *State) ProjectElementVisibility(project string, kind ElementKind, ref string) ElementVisibility {
	s.mu.Lock()
	defer s.mu.Unlock()
	idx, ok := s.projectIndexLocked(project)
	if !ok {
		return DefaultElementVisibility(kind)
	}
	return elementVisibilityOf(s.Projects[idx], kind, ref)
}

// ElementVisibleTo reports whether a person may see one element of a project. A project with no member shows every element to everyone, except a private element to anyone but the local person, as before members existed. A public-link element is also shown to whoever holds its token.
func (s *State) ElementVisibleTo(project string, kind ElementKind, ref, person, token string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	idx, ok := s.projectIndexLocked(project)
	if !ok {
		return false
	}
	target := s.Projects[idx]
	visibility := elementVisibilityOf(target, kind, ref)
	if visibility == ElementPublicLink && tokenMatches(elementOf(target, kind, ref).Token, token) {
		return true
	}
	if !target.governed() {
		return visibility != ElementPrivate || person == LocalPersonID
	}
	role, member := s.memberRoleLocked(target.Members, person)
	if !member {
		return false
	}
	if visibility == ElementPrivate {
		return role == ProjectRoleAdmin
	}
	return true
}

func elementVisibilityOf(target Project, kind ElementKind, ref string) ElementVisibility {
	if element := elementOf(target, kind, ref); element != nil {
		return element.Visibility
	}
	return DefaultElementVisibility(kind)
}

func elementOf(target Project, kind ElementKind, ref string) *ProjectElement {
	idx := elementIndex(target.Elements, kind, ref)
	if idx < 0 {
		return nil
	}
	return &target.Elements[idx]
}

func elementIndex(elements []ProjectElement, kind ElementKind, ref string) int {
	return slices.IndexFunc(elements, func(element ProjectElement) bool {
		return element.Kind == kind && element.Ref == ref
	})
}

func tokenMatches(stored, presented string) bool {
	return stored != "" && presented != "" && subtle.ConstantTimeCompare([]byte(stored), []byte(tokenDigest(presented))) == 1
}

func tokenDigest(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func newElementToken() string {
	return "lnk_" + rand.Text()
}
