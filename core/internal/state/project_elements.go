package state

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/schedule"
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

// ProjectActionElement is the journal action of an element visibility change.
const ProjectActionElement = "element.visibility"

// ErrUnknownElementKind reports an element kind that is not one of ElementKinds.
var ErrUnknownElementKind = errors.New("unknown element kind")

// ErrElementUnknown reports an element that the project does not hold: a memory not named after it, or a session or schedule that does not reach it.
var ErrElementUnknown = errors.New("the element is not in the project")

// ProjectElement is one element of a project whose visibility differs from the start its kind gives. Token is the opaque link of a public element, empty otherwise.
type ProjectElement struct {
	Kind       ElementKind `json:"kind"`
	Ref        string      `json:"ref"`
	Visibility Visibility  `json:"visibility"`
	Token      string      `json:"token,omitempty"`
}

// ParseElementKind reads an element kind word, one of the values of ElementKinds.
func ParseElementKind(text string) (ElementKind, error) {
	kind, ok := parseClosed(text, ElementKinds())
	if !ok {
		return "", fmt.Errorf("%w: %q", ErrUnknownElementKind, text)
	}
	return kind, nil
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

// SetProjectElementVisibility sets who may see one element of a project and journals the change under the name of actor. A public element gets a fresh opaque token, and moving it to any other visibility revokes that token. It returns the token of the element, empty unless it is public.
func (s *State) SetProjectElementVisibility(project string, kind ElementKind, ref string, visibility Visibility, actor Actor, now time.Time) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := ParseElementKind(string(kind)); err != nil {
		return "", err
	}
	if _, err := ParseVisibility(string(visibility)); err != nil {
		return "", err
	}
	var token string
	err := s.changeProjectLocked(project, actor, func(target *Project) error {
		if err := s.checkElementRefLocked(target, kind, ref); err != nil {
			return err
		}
		idx := elementIndex(target.Elements, kind, ref)
		if idx < 0 {
			target.Elements = append(target.Elements, ProjectElement{Kind: kind, Ref: ref})
			idx = len(target.Elements) - 1
		}
		element := &target.Elements[idx]
		element.Visibility = visibility
		element.Token = ""
		if visibility == VisibilityPublic {
			token = newElementToken()
			element.Token = tokenDigest(token)
		}
		recordProjectChange(target, now, actor.Label(), ProjectActionElement, string(kind)+":"+ref+"="+string(visibility), "")
		return nil
	})
	return token, err
}

func (s *State) checkElementRefLocked(target *Project, kind ElementKind, ref string) error {
	switch kind {
	case ElementRepo:
		if !slices.Contains(target.Repos, ref) {
			return fmt.Errorf("%w: %q in %q", ErrRepoNotInProject, ref, target.Name)
		}
	case ElementMemory:
		if ref != target.Name {
			return fmt.Errorf("%w: memory %q in %q", ErrElementUnknown, ref, target.Name)
		}
	case ElementSession:
		return s.checkSessionElementLocked(target, ref)
	case ElementSchedule:
		return s.checkScheduleElementLocked(target, ref)
	}
	return nil
}

func (s *State) checkSessionElementLocked(target *Project, ref string) error {
	idx, ok := s.sessionIndexLocked(ref)
	if !ok {
		return fmt.Errorf("%w: session %q", ErrElementUnknown, ref)
	}
	if pidx, found := s.projectOfSessionLocked(s.Sessions[idx]); !found || s.Projects[pidx].Name != target.Name {
		return fmt.Errorf("%w: session %q in %q", ErrElementUnknown, ref, target.Name)
	}
	return nil
}

func (s *State) checkScheduleElementLocked(target *Project, ref string) error {
	idx := slices.IndexFunc(s.Schedules, func(sched schedule.Schedule) bool { return sched.Name == ref })
	if idx >= 0 {
		reached, err := s.scheduleProjectsLocked(s.Schedules[idx])
		if err == nil && slices.ContainsFunc(reached, func(pidx int) bool { return s.Projects[pidx].Name == target.Name }) {
			return nil
		}
	}
	return fmt.Errorf("%w: schedule %q in %q", ErrElementUnknown, ref, target.Name)
}

// ProjectElementVisibility returns the visibility of one element of a project, or the start its kind gives when it has never been changed.
func (s *State) ProjectElementVisibility(project string, kind ElementKind, ref string) Visibility {
	s.mu.Lock()
	defer s.mu.Unlock()
	idx, ok := s.projectIndexLocked(project)
	if !ok {
		return DefaultElementVisibility(kind)
	}
	return elementVisibilityOf(s.Projects[idx], kind, ref)
}

// ElementVisibleTo reports whether a person may see one element of a project. A project with no member shows every element to everyone, except a private element to anyone but the local person, as before members existed. A public element is also shown to whoever holds its token.
func (s *State) ElementVisibleTo(project string, kind ElementKind, ref, person, token string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	idx, ok := s.projectIndexLocked(project)
	if !ok {
		return false
	}
	target := s.Projects[idx]
	visibility := elementVisibilityOf(target, kind, ref)
	if visibility == VisibilityPublic && tokenMatches(elementOf(target, kind, ref).Token, token) {
		return true
	}
	if !target.governed() {
		return visibility != VisibilityPrivate || Actor{Person: person}.IsLocal()
	}
	role, member := s.memberRoleLocked(target.Members, person)
	if !member {
		return false
	}
	if visibility == VisibilityPrivate {
		return role == ProjectRoleAdmin
	}
	return true
}

func elementVisibilityOf(target Project, kind ElementKind, ref string) Visibility {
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
