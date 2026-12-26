// Package sessioncmd declares the commands that act on a session: each reads its arguments, asks its domain, and renders what it
// answers.
package sessioncmd

import (
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/localized"
)

const paramName = "name"

var errMissingName = localized.NewSentinel(clitext.HostErrMissingName, "missing name")
