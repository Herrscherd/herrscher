package host

import (
	"github.com/Herrscherd/herrscher/core/internal/approval/approvecmd"
	"github.com/Herrscherd/herrscher/core/internal/connection/connectioncmd"
	"github.com/Herrscherd/herrscher/core/internal/organisation/organisationcmd"
)

const (
	paramSession = "session"
	nsAgent      = "agent"
	verbAdd      = "add"
	verbRemove   = "remove"
	nsApprove    = approvecmd.FamilyName
	verbAllow    = "allow"
	verbDeny     = "deny"
	nsPerson     = organisationcmd.PersonFamily
	nsOrg        = organisationcmd.OrgFamily
	nsConnection = connectioncmd.FamilyName
	verbSeed     = "seed"
)
