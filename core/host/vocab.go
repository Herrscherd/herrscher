package host

import (
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/approval/approvecmd"
	"github.com/Herrscherd/herrscher/core/internal/connection/connectioncmd"
	"github.com/Herrscherd/herrscher/core/internal/organisation/organisationcmd"
)

const (
	paramName       = "name"
	paramSSH        = "ssh"
	paramWorkspace  = "workspace"
	paramLang       = "lang"
	paramSession    = "session"
	paramAgent      = "agent"
	paramProject    = "project"
	nsSession       = "session"
	nsAgent         = "agent"
	verbList        = "list"
	verbAdd         = "add"
	verbRemove      = "remove"
	verbCreate      = "create"
	verbClose       = "close"
	nsApprove       = approvecmd.FamilyName
	verbAllow       = "allow"
	verbDeny        = "deny"
	nsSchedule      = "schedule"
	nsPerson        = organisationcmd.PersonFamily
	nsOrg           = organisationcmd.OrgFamily
	nsConnection    = connectioncmd.FamilyName
	verbSeed        = "seed"
	kindSession     = "session"
	kindLead        = "lead"
	kindWorker      = "worker"
	kindAgent       = "agent"
	kindSchedule    = "schedule"
	kindProject     = "project"
	liveSessionKind = "live session"
	kindVariable    = "variable"
	roleSession     = "session"
	roleLead        = "lead"
	roleParent      = "parent"
	roleWorker      = agent.RoleWorker
	keySession      = "session"
	keySchedule     = "schedule"
	keyStatus       = "status"
	authorSeed      = "seed"
	valueTrue       = "true"
	valueFalse      = "false"
)
