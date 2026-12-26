package host

import (
	"github.com/Herrscherd/herrscher/core/internal/approval/approvecmd"
	"github.com/Herrscherd/herrscher/core/internal/connection/connectioncmd"
	"github.com/Herrscherd/herrscher/core/internal/organisation/organisationcmd"
)

const (
	paramName    = "name"
	paramSession = "session"
	paramAgent   = "agent"
	paramProject = "project"
	nsSession    = "session"
	nsAgent      = "agent"
	nsBot        = "bot"
	verbList     = "list"
	verbAdd      = "add"
	verbRemove   = "remove"
	verbCreate   = "create"
	verbClose    = "close"
	nsApprove    = approvecmd.FamilyName
	verbAllow    = "allow"
	verbDeny     = "deny"
	nsPerson     = organisationcmd.PersonFamily
	nsOrg        = organisationcmd.OrgFamily
	nsConnection = connectioncmd.FamilyName
	verbSeed     = "seed"
	kindSession  = "session"
	kindAgent    = "agent"
	kindProject  = "project"
	paramKey     = "key"
	keySession   = "session"
	keyStatus    = "status"
	valueTrue    = "true"
)
