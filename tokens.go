package main

import (
	"time"
)

const (
	argJSON            = "--json"
	argName            = "--name"
	verbSession        = "session"
	attachVerbName     = "attach"
	cmdInstall         = "install"
	cmdStatus          = "status"
	cmdUpdate          = "update"
	cmdUninstall       = "uninstall"
	cmdRestart         = "restart"
	exitUsage          = 2
	minArgsWithCommand = 2
	envLineInitial     = 64 * 1024
	modeSecret         = 0o600
	announceInterval   = 2 * time.Second
)
