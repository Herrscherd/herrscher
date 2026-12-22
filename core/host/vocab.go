package host

import (
	"github.com/Herrscherd/herrscher/core/internal/agent"
)

const (
	paramName       = "name"
	paramSSH        = "ssh"
	paramWorkspace  = "workspace"
	paramLang       = "lang"
	paramSession    = "session"
	paramAgent      = "agent"
	nsSession       = "session"
	nsAgent         = "agent"
	verbCreate      = "create"
	nsApprove       = "approve"
	verbAllow       = "allow"
	verbDeny        = "deny"
	nsSchedule      = "schedule"
	nsPerson        = "person"
	nsConnection    = "connection"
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
