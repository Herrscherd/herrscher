package state

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
)

// ProjectRole is what a member may do in a project. It is a third axis, apart from the daemon's roles and an organisation's.
type ProjectRole string

const (
	// ProjectRoleAdmin owns the project: it manages the members, the hosts and the visibility.
	ProjectRoleAdmin ProjectRole = "admin"
	// ProjectRoleWrite launches sessions in the project and writes its memory.
	ProjectRoleWrite ProjectRole = "ecrire"
	// ProjectRoleRead sees the project and launches nothing.
	ProjectRoleRead ProjectRole = "lire"
)

// Visibility says who may see a project beyond the reach of its members.
type Visibility string

const (
	// VisibilityPrivate shows the project to its admins only.
	VisibilityPrivate Visibility = "private"
	// VisibilityProject shows the project to every member.
	VisibilityProject Visibility = "project"
	// VisibilityOrg shows the project to the members of the organisations it holds, and to its direct members.
	VisibilityOrg Visibility = "org"
	// VisibilityPublic shows the project to anyone who asks.
	VisibilityPublic Visibility = "public"
)

// Project change actions recorded in the journal.
const (
	ProjectActionMemberAdded   = "member.added"
	ProjectActionMemberRemoved = "member.removed"
	ProjectActionMemberRole    = "member.role"
	ProjectActionHostAdded     = "host.added"
	ProjectActionVisibility    = "visibility"
	ProjectActionConnection    = "connection.attached"
)

var (
	// ErrUnknownProjectRole reports a project role that is neither admin, ecrire nor lire.
	ErrUnknownProjectRole = errors.New("the project role must be admin, ecrire or lire")
	// ErrUnknownVisibility reports a visibility that is neither private, project, org nor public.
	ErrUnknownVisibility = errors.New("the visibility must be private, project, org or public")
	// ErrProjectLastOwner reports a removal or a demotion that would leave a project with no admin.
	ErrProjectLastOwner = errors.New("the last owner of a project cannot leave it")
	// ErrProjectNotMember reports an action by a person who holds no role in the project.
	ErrProjectNotMember = errors.New("the person is not a member of the project")
	// ErrProjectRole reports an action by a member whose project role is too low.
	ErrProjectRole = errors.New("the person's role in the project is too low for this action")
	// ErrProjectMemberUnknown reports a member that is neither a registered person nor a registered organisation.
	ErrProjectMemberUnknown = errors.New("no such project member: no person or organisation with that identifier")
	// ErrProjectMemberListed reports an add of a member the project already holds.
	ErrProjectMemberListed = errors.New("the member is already in the project")
	// ErrProjectHostUnknown reports a session placed on a host the project does not live on.
	ErrProjectHostUnknown = errors.New("the host is not a host of the project")
	// ErrProjectHostListed reports an add of a host the project already lives on.
	ErrProjectHostListed = errors.New("the host is already a host of the project")
	// ErrProjectConnectionListed reports an attach of a connection the project already holds.
	ErrProjectConnectionListed = errors.New("the connection is already attached to the project")
	// ErrProjectNotGoverned reports an invitation to a project that has no member yet: an open project is joined by nobody.
	ErrProjectNotGoverned = errors.New("the project has no member yet, so nobody can be invited to it")
)

// ProjectMember is one member of a project: a registered person, or an organisation written org:<name>, whose role its members inherit.
type ProjectMember struct {
	Member string      `json:"member"`
	Role   ProjectRole `json:"role"`
}

// ProjectChange is one entry of a project's journal: who changed what, and when.
type ProjectChange struct {
	At      time.Time   `json:"at"`
	By      string      `json:"by"`
	Action  string      `json:"action"`
	Subject string      `json:"subject"`
	Role    ProjectRole `json:"role,omitempty"`
}

// ProjectRight is what a person holds on a project, resolved by ProjectRightOn from their own membership and that of their organisations.
type ProjectRight struct {
	Member bool
	Role   ProjectRole
}

// Manages reports whether the right lets its holder change the members, the hosts and the visibility.
func (r ProjectRight) Manages() bool {
	return r.Member && r.Role == ProjectRoleAdmin
}

// Writes reports whether the right lets its holder launch sessions in the project and write its memory.
func (r ProjectRight) Writes() bool {
	return r.Member && r.Role.rank() >= ProjectRoleWrite.rank()
}

// ProjectRoleError reports the role a project action needs when the person holds a lower one.
type ProjectRoleError struct {
	Project  string
	Person   string
	Required ProjectRole
}

// Error names the project, the person and the role the action needs.
func (e *ProjectRoleError) Error() string {
	return fmt.Sprintf("%s: %q needs the role %q in project %q", ErrProjectRole, e.Person, e.Required, e.Project)
}

// Is matches ErrProjectRole, so callers can test the sentinel without the role.
func (e *ProjectRoleError) Is(target error) bool {
	return target == ErrProjectRole
}

// ParseProjectRole reads a project role word: admin, ecrire or lire.
func ParseProjectRole(text string) (ProjectRole, error) {
	role := ProjectRole(strings.ToLower(strings.TrimSpace(text)))
	if role.rank() == 0 {
		return "", fmt.Errorf("%w: %q", ErrUnknownProjectRole, text)
	}
	return role, nil
}

// ParseVisibility reads a visibility word: private, project, org or public.
func ParseVisibility(text string) (Visibility, error) {
	visibility := Visibility(strings.ToLower(strings.TrimSpace(text)))
	switch visibility {
	case VisibilityPrivate, VisibilityProject, VisibilityOrg, VisibilityPublic:
		return visibility, nil
	}
	return "", fmt.Errorf("%w: %q", ErrUnknownVisibility, text)
}

const (
	projectRoleRankRead = iota + 1
	projectRoleRankWrite
	projectRoleRankAdmin
)

func (r ProjectRole) rank() int {
	switch r {
	case ProjectRoleAdmin:
		return projectRoleRankAdmin
	case ProjectRoleWrite:
		return projectRoleRankWrite
	case ProjectRoleRead:
		return projectRoleRankRead
	}
	return 0
}

// ProjectRightOn resolves what a person holds on a project. A person holds the role of their own membership, or of an organisation they belong to that is a member, whichever is higher.
func (s *State) ProjectRightOn(project, person string) ProjectRight {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.projectRightLocked(project, person)
}

func (s *State) projectRightLocked(project, person string) ProjectRight {
	idx, ok := s.projectIndexLocked(project)
	if !ok {
		return ProjectRight{}
	}
	role, member := s.memberRoleLocked(s.Projects[idx].Members, person)
	return ProjectRight{Member: member, Role: role}
}

// RequireProjectRole reports ErrNoProject, ErrProjectNotMember or a ProjectRoleError unless the person holds the role or a higher one.
func (s *State) RequireProjectRole(project, person string, required ProjectRole) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.requireProjectRoleLocked(project, person, required)
}

// RequireProjectAdmin admits the admins of a project, and on an open project only the local person, who alone may turn it into a governed one.
func (s *State) RequireProjectAdmin(project, person string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.requireProjectAdminLocked(project, person)
}

func (s *State) requireProjectAdminLocked(project, person string) error {
	idx, ok := s.projectIndexLocked(project)
	if !ok {
		return fmt.Errorf("%w: %q", ErrNoProject, project)
	}
	if !s.Projects[idx].governed() && person != LocalPersonID {
		return &ProjectRoleError{Project: project, Person: person, Required: ProjectRoleAdmin}
	}
	return s.requireProjectRoleLocked(project, person, ProjectRoleAdmin)
}

// RequireSessionProjectRole applies RequireProjectRole to the project a session belongs to, found by its identifier. A session without a project needs no role.
func (s *State) RequireSessionProjectRole(session, person string, required ProjectRole) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	idx, ok := s.sessionIndexLocked(session)
	if !ok {
		return fmt.Errorf("%w: %q", errNoSession, session)
	}
	pidx, found := s.projectOfSessionLocked(s.Sessions[idx])
	if !found {
		return nil
	}
	return s.requireRoleAtLocked(pidx, person, required)
}

// RequireSessionMemoryRole admits a person whose role in the session's memory project is at least required.
func (s *State) RequireSessionMemoryRole(session, person string, required ProjectRole) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	idx, ok := s.sessionIndexLocked(session)
	if !ok {
		return fmt.Errorf("%w: %q", errNoSession, session)
	}
	pidx, found := s.memoryProjectOfSessionLocked(s.Sessions[idx])
	if !found {
		return nil
	}
	return s.requireRoleAtLocked(pidx, person, required)
}

func (s *State) memoryProjectOfSessionLocked(sess Session) (int, bool) {
	if sess.MemoryProjectID != "" {
		return s.projectIndexByIDLocked(sess.MemoryProjectID)
	}
	if sess.MemoryProject != "" {
		return s.projectIndexLocked(sess.MemoryProject)
	}
	return s.projectOfSessionLocked(sess)
}

func (s *State) requireProjectRoleLocked(project, person string, required ProjectRole) error {
	idx, ok := s.projectIndexLocked(project)
	if !ok {
		return fmt.Errorf("%w: %q", ErrNoProject, project)
	}
	return s.requireRoleAtLocked(idx, person, required)
}

func (s *State) requireRoleAtLocked(idx int, person string, required ProjectRole) error {
	project := s.Projects[idx]
	if !project.governed() {
		return nil
	}
	role, member := s.memberRoleLocked(project.Members, person)
	if !member {
		return fmt.Errorf("%w: %q in %q", ErrProjectNotMember, person, project.Name)
	}
	if role.rank() < required.rank() {
		return &ProjectRoleError{Project: project.Name, Person: person, Required: required}
	}
	return nil
}

// ProjectVisibleTo reports whether a person may see a project, by its visibility.
func (s *State) ProjectVisibleTo(project, person string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	idx, ok := s.projectIndexLocked(project)
	if !ok {
		return false
	}
	if !s.Projects[idx].governed() {
		return true
	}
	role, member := s.memberRoleLocked(s.Projects[idx].Members, person)
	switch s.Projects[idx].Visibility {
	case VisibilityPublic:
		return true
	case VisibilityPrivate:
		return member && role == ProjectRoleAdmin
	case VisibilityProject, VisibilityOrg:
		return member
	}
	return member
}

// ProjectHostFor returns the host a session in the project runs on. An empty request takes the project's first host. A project that names no host accepts any request, as before hosts were declared.
func (s *State) ProjectHostFor(project, requested string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	idx, ok := s.projectIndexLocked(project)
	if !ok {
		return requested, nil
	}
	return s.projectHostAtLocked(idx, requested)
}

// SessionProjectHost applies ProjectHostFor to the project a session belongs to, found by its identifier. A session without a project accepts any host.
func (s *State) SessionProjectHost(session, requested string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	idx, ok := s.sessionIndexLocked(session)
	if !ok {
		return "", fmt.Errorf("%w: %q", errNoSession, session)
	}
	pidx, found := s.projectOfSessionLocked(s.Sessions[idx])
	if !found {
		return requested, nil
	}
	return s.projectHostAtLocked(pidx, requested)
}

func (s *State) projectHostAtLocked(idx int, requested string) (string, error) {
	project := s.Projects[idx]
	hosts := project.Hosts
	switch {
	case len(hosts) == 0:
		return requested, nil
	case requested == "":
		return hosts[0], nil
	case slices.Contains(hosts, requested):
		return requested, nil
	}
	return "", fmt.Errorf("%w: %q for %q", ErrProjectHostUnknown, requested, project.Name)
}

// AddProjectMember adds a person or an organisation to a project with a role, and journals it under the name of actor.
func (s *State) AddProjectMember(project, member string, role ProjectRole, actor string, now time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if role.rank() == 0 {
		return fmt.Errorf("%w: %q", ErrUnknownProjectRole, role)
	}
	if err := s.checkMemberLocked(member); err != nil {
		return err
	}
	return s.changeProjectLocked(project, actor, func(target *Project) error {
		return addMemberTo(target, member, role, actor, now)
	})
}

func addMemberTo(target *Project, member string, role ProjectRole, actor string, now time.Time) error {
	if !target.governed() && actor != "" {
		target.Members = append(target.Members, ProjectMember{Member: actor, Role: ProjectRoleAdmin})
		recordProjectChange(target, now, actor, ProjectActionMemberAdded, actor, ProjectRoleAdmin)
		if member == actor {
			return nil
		}
	}
	if memberIndex(target.Members, member) >= 0 {
		return fmt.Errorf("%w: %q in %q", ErrProjectMemberListed, member, target.Name)
	}
	target.Members = append(target.Members, ProjectMember{Member: member, Role: role})
	recordProjectChange(target, now, actor, ProjectActionMemberAdded, member, role)
	return nil
}

// RemoveProjectMember removes a person or an organisation from a project. The last owner is never removed.
// An organisation that leaves also takes its connections off the project, and the rest of the project stays where it is.
func (s *State) RemoveProjectMember(project, member, actor string, now time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.changeProjectLocked(project, actor, func(target *Project) error {
		idx := memberIndex(target.Members, member)
		if idx < 0 {
			return fmt.Errorf("%w: %q in %q", ErrProjectMemberUnknown, member, project)
		}
		if target.Members[idx].Role == ProjectRoleAdmin && ownersOf(target.Members) == 1 {
			return fmt.Errorf("%w: %q", ErrProjectLastOwner, project)
		}
		target.Members = slices.Delete(target.Members, idx, idx+1)
		if org, isOrg := OrgOfOwner(member); isOrg {
			target.Connections = slices.DeleteFunc(target.Connections, func(connID string) bool {
				return s.ownerLocked(connID) == OrgOwner(org)
			})
		}
		recordProjectChange(target, now, actor, ProjectActionMemberRemoved, member, "")
		return nil
	})
}

// SetProjectMemberRole changes the role of a member. The last owner cannot be demoted.
func (s *State) SetProjectMemberRole(project, member string, role ProjectRole, actor string, now time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if role.rank() == 0 {
		return fmt.Errorf("%w: %q", ErrUnknownProjectRole, role)
	}
	return s.changeProjectLocked(project, actor, func(target *Project) error {
		idx := memberIndex(target.Members, member)
		if idx < 0 {
			return fmt.Errorf("%w: %q in %q", ErrProjectMemberUnknown, member, project)
		}
		if target.Members[idx].Role == ProjectRoleAdmin && role != ProjectRoleAdmin && ownersOf(target.Members) == 1 {
			return fmt.Errorf("%w: %q", ErrProjectLastOwner, project)
		}
		target.Members[idx].Role = role
		recordProjectChange(target, now, actor, ProjectActionMemberRole, member, role)
		return nil
	})
}

// AddProjectHost declares a host the project lives on. The host must be registered.
func (s *State) AddProjectHost(project, host, actor string, now time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.hostRecordedLocked(host) {
		return fmt.Errorf("%w: %q", ErrUnknownHost, host)
	}
	return s.changeProjectLocked(project, actor, func(target *Project) error {
		if slices.Contains(target.Hosts, host) {
			return fmt.Errorf("%w: %q for %q", ErrProjectHostListed, host, project)
		}
		target.Hosts = append(target.Hosts, host)
		recordProjectChange(target, now, actor, ProjectActionHostAdded, host, "")
		return nil
	})
}

// SetProjectVisibility sets who may see a project beyond its members.
func (s *State) SetProjectVisibility(project string, visibility Visibility, actor string, now time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := ParseVisibility(string(visibility)); err != nil {
		return err
	}
	return s.changeProjectLocked(project, actor, func(target *Project) error {
		target.Visibility = visibility
		recordProjectChange(target, now, actor, ProjectActionVisibility, string(visibility), "")
		return nil
	})
}

// AttachProjectConnection attaches a connection the daemon holds to a project. The connection keeps its owner.
func (s *State) AttachProjectConnection(project, connID, actor string, now time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.markIndexLocked(connID) < 0 {
		return fmt.Errorf("%w: %q", ErrConnectionUnknown, connID)
	}
	return s.changeProjectLocked(project, actor, func(target *Project) error {
		if slices.Contains(target.Connections, connID) {
			return fmt.Errorf("%w: %q in %q", ErrProjectConnectionListed, connID, project)
		}
		target.Connections = append(target.Connections, connID)
		recordProjectChange(target, now, actor, ProjectActionConnection, connID, "")
		return nil
	})
}

func (s *State) changeProjectLocked(project, actor string, change func(*Project) error) error {
	idx, ok := s.projectIndexLocked(project)
	if !ok {
		return fmt.Errorf("%w: %q", ErrNoProject, project)
	}
	if err := s.requireRoleAtLocked(idx, actor, ProjectRoleAdmin); err != nil {
		return err
	}
	previous := s.cloneProjectsLocked()
	if err := change(&s.Projects[idx]); err != nil {
		s.Projects = previous
		return err
	}
	return s.saveProjectsLocked(previous)
}

func (s *State) checkMemberLocked(member string) error {
	if org, isOrg := OrgOfOwner(member); isOrg {
		if s.orgIndexLocked(org) < 0 {
			return fmt.Errorf("%w: %q", ErrProjectMemberUnknown, member)
		}
		return nil
	}
	if s.personIndexLocked(member) < 0 {
		return fmt.Errorf("%w: %q", ErrProjectMemberUnknown, member)
	}
	return nil
}

func (s *State) hostRecordedLocked(name string) bool {
	for idx := range s.Hosts {
		if s.Hosts[idx].Name == name {
			return true
		}
	}
	return false
}

func (s *State) memberRoleLocked(members []ProjectMember, person string) (ProjectRole, bool) {
	var best ProjectRole
	member := false
	for idx := range members {
		role, holds := s.holdsThroughLocked(members[idx], person)
		if !holds {
			continue
		}
		if !member || role.rank() > best.rank() {
			best = role
		}
		member = true
	}
	return best, member
}

func (s *State) holdsThroughLocked(entry ProjectMember, person string) (ProjectRole, bool) {
	if entry.Member == person {
		return entry.Role, true
	}
	org, isOrg := OrgOfOwner(entry.Member)
	if !isOrg {
		return "", false
	}
	if _, member := s.orgRoleLocked(org, person); member {
		return entry.Role, true
	}
	return "", false
}

func memberIndex(members []ProjectMember, member string) int {
	return slices.IndexFunc(members, func(entry ProjectMember) bool { return entry.Member == member })
}

func ownersOf(members []ProjectMember) int {
	count := 0
	for idx := range members {
		if members[idx].Role == ProjectRoleAdmin {
			count++
		}
	}
	return count
}

func recordProjectChange(target *Project, now time.Time, actor, action, subject string, role ProjectRole) {
	target.Journal = append(target.Journal, ProjectChange{At: now, By: actor, Action: action, Subject: subject, Role: role})
}
