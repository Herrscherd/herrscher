package main

import "time"

const (
	argJSON            = "--json"
	argName            = "--name"
	verbSession        = "session"
	cmdInstall         = "install"
	cmdStatus          = "status"
	cmdUpdate          = "update"
	exitUsage          = 2
	minArgsWithCommand = 2
	quotedMinLen       = 2
	envLineInitial     = 64 * 1024
	envLineLimit       = 1 << 20
	modeSecret         = 0o600
	announceInterval   = 2 * time.Second
)
