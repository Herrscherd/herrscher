// Package terminalcmd declares the commands only a terminal can run, and those the daemon runs by starting the herrscher program again.
package terminalcmd

import (
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

// Parameter names shared by the commands of this package and the client that reads them.
const (
	HostFlagParam = "host"
	ModuleParam   = "module"
	ProbeParam    = "probe"
	NoBuildParam  = "no-build"
	NoTrialParam  = "no-trial"
	ListParam     = "list"
	YesParam      = "yes"
	WithParam     = "with"
)

// AccountHostParam names the host on which `account add` connects the account.
const AccountHostParam = "host"

// ConnectHostParam is the name of the --host flag of connect login and connect logout.
const ConnectHostParam = "host"

// ConnectFoldersParam is the name of the --folders flag of connect login.
const ConnectFoldersParam = "folders"

// FamilyAccount is the family of the model accounts of this machine.
const FamilyAccount = "account"

// Verbs of the account family.
const (
	VerbList    = "list"
	VerbAdd     = "add"
	VerbRemove  = "remove"
	VerbDefault = "default"
	VerbLabel   = "label"
)

const (
	familySetup    = "setup"
	familyConnect  = "connect"
	familyProxy    = "proxy"
	familyPlugin   = "plugin"
	verbCommand    = "command"
	verbEvents     = "events"
	verbCheck      = "check"
	verbRun        = "run"
	verbScreen     = "screen"
	verbPin        = "pin"
	verbUnpin      = "unpin"
	verbStatus     = "status"
	verbLogin      = "login"
	verbLogout     = "logout"
	verbRm         = "rm"
	flagYes        = "--yes"
	flagNoBuild    = "--no-build"
	flagProbe      = "--probe"
	pluginResource = contracts.Resource(familyPlugin)
)

const (
	interactiveBound = time.Hour
	childReadWait    = 2 * time.Minute
	childBuildWait   = 15 * time.Minute
)

// SetupCategoryNames lists the categories accepted by setup run, in catalog order.
func SetupCategoryNames() []string {
	return []string{"gateway", "backend", "memory", "orchestrator", "extractor", "skills", "compactor"}
}
