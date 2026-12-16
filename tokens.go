package main

import (
	"time"

	"github.com/Herrscherd/herrscher/core/host"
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
	quotedMinLen       = 2
	envLineInitial     = 64 * 1024
	envLineLimit       = host.EnvFileLineMax
	modeSecret         = 0o600
	announceInterval   = 2 * time.Second
)
