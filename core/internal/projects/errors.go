package projects

import (
	"fmt"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/localized"
)

var (
	// ErrExists reports an add of a project name that is already registered.
	ErrExists = localized.NewSentinel(clitext.StateFaultProjectExists, "the project already exists")
	// ErrUnknown reports a reference to a project that is not registered.
	ErrUnknown = localized.NewSentinel(clitext.StateFaultNoProject, "no such project")
	// ErrRepoListed reports an add of a repository the project already holds.
	ErrRepoListed = localized.NewSentinel(clitext.ProjectRepoListed, "the repository is already in the project")
	// ErrRepoNotInProject reports a repository the project does not hold.
	ErrRepoNotInProject = localized.NewSentinel(clitext.StateFaultRepoNotListed, "the repository is not in the project")
	// ErrUnknownRole reports a project role that is not one of Roles.
	ErrUnknownRole = localized.NewSentinel(clitext.StateFaultUnknownProjectRole, "unknown project role")
	// ErrUnknownVisibility reports a visibility that is not one of Visibilities.
	ErrUnknownVisibility = localized.NewSentinel(clitext.StateFaultUnknownVisibility, "unknown visibility")
	// ErrLastOwner reports a removal or a demotion that would leave a project with no admin.
	ErrLastOwner = localized.NewSentinel(clitext.StateFaultProjectLastOwner, "the last owner of a project cannot leave it")
	// ErrNotMember reports an action by a person who holds no role in the project.
	ErrNotMember = localized.NewSentinel(clitext.StateFaultProjectNotMember, "the person is not a member of the project")
	// ErrRole reports an action by a member whose project role is too low.
	ErrRole = localized.NewSentinel(clitext.StateFaultProjectRole, "the person's role in the project is too low for this action")
	// ErrMemberUnknown reports a member that is neither a registered person nor a registered organisation.
	ErrMemberUnknown = localized.NewSentinel(clitext.StateFaultProjectMemberUnknown, "no such project member: no person or organisation with that identifier")
	// ErrMemberListed reports an add of a member the project already holds.
	ErrMemberListed = localized.NewSentinel(clitext.ProjectMemberListed, "the member is already in the project")
	// ErrHostUnknown reports a session placed on a host the project does not live on.
	ErrHostUnknown = localized.NewSentinel(clitext.StateFaultProjectHostUnknown, "the host is not a host of the project")
	// ErrHostUnregistered reports a host the daemon does not know, so no project can live on it.
	ErrHostUnregistered = localized.NewSentinel(clitext.HostFaultUnknownHost, "the host is not registered")
	// ErrHostListed reports an add of a host the project already lives on.
	ErrHostListed = localized.NewSentinel(clitext.ProjectHostListed, "the host is already a host of the project")
	// ErrConnectionListed reports an attach of a connection the project already holds.
	ErrConnectionListed = localized.NewSentinel(clitext.ProjectConnectionListed, "the connection is already attached to the project")
	// ErrNotGoverned reports an invitation to a project that has no member yet: an open project is joined by nobody.
	ErrNotGoverned = localized.NewSentinel(clitext.StateFaultProjectNotGoverned, "the project has no member yet, so nobody can be invited to it")
	// ErrUnknownElementKind reports an element kind that is not one of ElementKinds.
	ErrUnknownElementKind = localized.NewSentinel(clitext.StateFaultUnknownElementKind, "unknown element kind")
	// ErrElementUnknown reports an element that the project does not hold: a memory not named after it, or a session or schedule that does not reach it.
	ErrElementUnknown = localized.NewSentinel(clitext.ProjectElementUnknown, "the element is not in the project")
	// ErrAbbrevInvalid reports an abbreviation that is not one to three ASCII letters.
	ErrAbbrevInvalid = localized.NewSentinel(clitext.StateFaultAbbrevInvalid, "the project abbreviation must be one to three ASCII letters")
)

// Unknown reports that no project has the name project.
func Unknown(project string) error {
	return fmt.Errorf("%w: %q", ErrUnknown, project)
}

// RoleError reports the role a project action needs when the person holds a lower one.
type RoleError struct {
	Project  string
	Person   string
	Required Role
}

// Error names the project, the person and the role the action needs.
func (e *RoleError) Error() string {
	return fmt.Sprintf("%s: %q needs the role %q in project %q", ErrRole, e.Person, e.Required, e.Project)
}

// Is matches ErrRole, so callers can test the sentinel without the role.
func (e *RoleError) Is(target error) bool {
	return target == ErrRole
}
