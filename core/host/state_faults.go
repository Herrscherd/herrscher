package host

import (
	"errors"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/connection"
	"github.com/Herrscherd/herrscher/core/internal/forge"
	"github.com/Herrscherd/herrscher/core/internal/mcp"
	"github.com/Herrscherd/herrscher/core/internal/organisation"
	"github.com/Herrscherd/herrscher/core/internal/projects"
	"github.com/Herrscherd/herrscher/core/internal/skilllibrary"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/localized"
)

type stateFault struct {
	sentinel error
	key      clitext.Key
}

func stateFaults() []stateFault {
	return []stateFault{
		{connection.ErrUnknown, clitext.StateFaultConnectionUnknown},
		{connection.ErrInUse, clitext.StateFaultConnectionInUse},
		{connection.ErrExists, clitext.StateFaultConnectionExists},
		{connection.ErrNotMember, clitext.HostFaultConnectionNotMember},
		{connection.ErrNoQuestion, clitext.HostFaultNoPendingChoice},
		{organisation.ErrAlreadyOwns, clitext.StateFaultConnectionAlreadyInOrg},
		{connection.ErrShareUnknown, clitext.HostFaultConnectionShareUnknown},
		{connection.ErrShareTargetUnknown, clitext.HostFaultConnectionShareTargetUnknown},
		{connection.ErrShareKindUnsupported, clitext.HostFaultConnectionShareKind},
		{connection.ErrSharePermission, clitext.StateFaultSharePermission},
		{organisation.ErrExists, clitext.StateFaultOrgExists},
		{organisation.ErrUnknown, clitext.StateFaultOrgUnknown},
		{organisation.ErrNotMember, clitext.StateFaultOrgNotMember},
		{organisation.ErrRole, clitext.StateFaultOrgRole},
		{organisation.ErrLastAdmin, clitext.StateFaultOrgLastAdmin},
		{organisation.ErrOwnsConnections, clitext.StateFaultOrgOwnsConnections},
		{organisation.ErrOwnsSkills, clitext.StateFaultOrgOwnsSkills},
		{organisation.ErrInviteUnknown, clitext.ProjectInviteUnknown},
		{organisation.ErrInviteExpired, clitext.ProjectInviteExpired},
		{organisation.ErrPersonExists, clitext.StateFaultPersonExists},
		{organisation.ErrPersonUnknown, clitext.StateFaultUnknownPerson},
		{organisation.ErrIdentityLinked, clitext.StateFaultIdentityLinked},
		{authz.ErrCallerUnlinked, clitext.HostFaultCallerUnlinked},
		{projects.ErrExists, clitext.StateFaultProjectExists},
		{projects.ErrUnknown, clitext.StateFaultNoProject},
		{state.ErrSessionHasProject, clitext.StateFaultSessionHasProject},
		{projects.ErrRepoListed, clitext.ProjectRepoListed},
		{projects.ErrRepoNotInProject, clitext.StateFaultRepoNotListed},
		{projects.ErrUnknownRole, clitext.StateFaultUnknownProjectRole},
		{projects.ErrUnknownVisibility, clitext.StateFaultUnknownVisibility},
		{projects.ErrLastOwner, clitext.StateFaultProjectLastOwner},
		{projects.ErrNotMember, clitext.StateFaultProjectNotMember},
		{projects.ErrRole, clitext.StateFaultProjectRole},
		{projects.ErrMemberUnknown, clitext.StateFaultProjectMemberUnknown},
		{projects.ErrMemberListed, clitext.ProjectMemberListed},
		{projects.ErrHostUnknown, clitext.StateFaultProjectHostUnknown},
		{projects.ErrHostUnregistered, clitext.HostFaultUnknownHost},
		{projects.ErrHostListed, clitext.ProjectHostListed},
		{projects.ErrConnectionListed, clitext.ProjectConnectionListed},
		{projects.ErrNotGoverned, clitext.StateFaultProjectNotGoverned},
		{projects.ErrElementUnknown, clitext.ProjectElementUnknown},
		{projects.ErrUnknownElementKind, clitext.StateFaultUnknownElementKind},
		{forge.ErrPullRequestRecorded, clitext.StateFaultPullRequestRecorded},
		{forge.ErrPullRequestOpening, clitext.StateFaultPullRequestOpening},
		{forge.ErrPullRequestMismatch, clitext.StateFaultPullRequestMismatch},
		{state.ErrInstanceIDRecorded, clitext.StateFaultInstanceIDRecorded},
		{forge.ErrAgentReviewState, clitext.StateFaultAgentReviewState},
		{mcp.ErrServerExists, clitext.StateFaultMCPServerExists},
		{mcp.ErrUnknownServer, clitext.StateFaultUnknownMCPServer},
		{mcp.ErrInvalidTool, clitext.StateFaultInvalidMCPTool},
		{mcp.ErrInvalidToolRule, clitext.StateFaultInvalidMCPToolRule},
		{projects.ErrAbbrevInvalid, clitext.StateFaultAbbrevInvalid},
		{state.ErrSessionTitle, clitext.StateFaultSessionTitleInvalid},
		{state.ErrSalonInUse, clitext.StateFaultSalonInUse},
		{state.ErrLineCommentLimit, clitext.StateFaultLineCommentLimit},
		{state.ErrLineCommentEmpty, clitext.StateFaultLineCommentEmpty},
		{state.ErrLineCommentBody, clitext.StateFaultLineCommentBody},
		{state.ErrLineCommentPath, clitext.StateFaultLineCommentPath},
		{state.ErrLineCommentLine, clitext.StateFaultLineCommentLine},
		{state.ErrLineCommentMissing, clitext.StateFaultLineCommentMissing},
		{state.ErrLineCommentPerson, clitext.StateFaultLineCommentPerson},
		{skilllibrary.ErrNoActivationName, clitext.StateFaultNoSkillName},
		{skilllibrary.ErrCondition, clitext.StateFaultSkillCondition},
		{state.ErrAccountChanged, clitext.HostFaultAccountChanged},
	}
}

func stateFaultSentinels(err error) []localized.SentinelError {
	var found []localized.SentinelError
	for _, fault := range stateFaults() {
		if errors.Is(err, fault.sentinel) {
			found = append(found, localized.NewSentinel(fault.key, fault.sentinel.Error()))
		}
	}
	return found
}
