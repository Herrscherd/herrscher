package host

import (
	"errors"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/connection"
	"github.com/Herrscherd/herrscher/core/internal/mcp"
	"github.com/Herrscherd/herrscher/core/internal/organisation"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/localized"
)

type stateFault struct {
	sentinel error
	key      clitext.Key
}

func stateFaults() []stateFault {
	return []stateFault{
		{state.ErrUnknownFullPolicy, clitext.HostFaultWhenFullInvalid},
		{state.ErrUnknownHost, clitext.HostFaultUnknownHost},
		{state.ErrHostReplaced, clitext.HostFaultHostReplaced},
		{state.ErrHostExists, clitext.HostFaultHostExists},
		{state.ErrHostFull, clitext.HostFaultHostFull},
		{state.ErrPriceAmount, clitext.HostFaultPriceAmount},
		{state.ErrPriceCurrency, clitext.HostFaultPriceCurrency},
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
		{state.ErrCallerUnlinked, clitext.HostFaultCallerUnlinked},
		{state.ErrProjectExists, clitext.StateFaultProjectExists},
		{state.ErrNoProject, clitext.StateFaultNoProject},
		{state.ErrSessionHasProject, clitext.StateFaultSessionHasProject},
		{state.ErrRepoListed, clitext.ProjectRepoListed},
		{state.ErrRepoNotListed, clitext.StateFaultRepoNotListed},
		{state.ErrRepoNotInProject, clitext.StateFaultRepoNotListed},
		{state.ErrUnknownProjectRole, clitext.StateFaultUnknownProjectRole},
		{state.ErrUnknownVisibility, clitext.StateFaultUnknownVisibility},
		{state.ErrProjectLastOwner, clitext.StateFaultProjectLastOwner},
		{state.ErrProjectNotMember, clitext.StateFaultProjectNotMember},
		{state.ErrProjectRole, clitext.StateFaultProjectRole},
		{state.ErrProjectMemberUnknown, clitext.StateFaultProjectMemberUnknown},
		{state.ErrProjectMemberListed, clitext.ProjectMemberListed},
		{state.ErrProjectHostUnknown, clitext.StateFaultProjectHostUnknown},
		{state.ErrProjectHostListed, clitext.ProjectHostListed},
		{state.ErrProjectConnectionListed, clitext.ProjectConnectionListed},
		{state.ErrProjectNotGoverned, clitext.StateFaultProjectNotGoverned},
		{state.ErrElementUnknown, clitext.ProjectElementUnknown},
		{state.ErrUnknownElementKind, clitext.StateFaultUnknownElementKind},
		{state.ErrPullRequestRecorded, clitext.StateFaultPullRequestRecorded},
		{state.ErrPullRequestOpening, clitext.StateFaultPullRequestOpening},
		{state.ErrPullRequestMismatch, clitext.StateFaultPullRequestMismatch},
		{state.ErrInstanceIDRecorded, clitext.StateFaultInstanceIDRecorded},
		{state.ErrScheduleExists, clitext.StateFaultScheduleExists},
		{state.ErrAgentReviewState, clitext.StateFaultAgentReviewState},
		{mcp.ErrServerExists, clitext.StateFaultMCPServerExists},
		{mcp.ErrUnknownServer, clitext.StateFaultUnknownMCPServer},
		{mcp.ErrInvalidTool, clitext.StateFaultInvalidMCPTool},
		{mcp.ErrInvalidToolRule, clitext.StateFaultInvalidMCPToolRule},
		{state.ErrAbbrevInvalid, clitext.StateFaultAbbrevInvalid},
		{state.ErrSessionTitle, clitext.StateFaultSessionTitleInvalid},
		{state.ErrSalonInUse, clitext.StateFaultSalonInUse},
		{state.ErrNoSkillName, clitext.StateFaultNoSkillName},
		{state.ErrSkillCondition, clitext.StateFaultSkillCondition},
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
