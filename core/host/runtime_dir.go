package host

import (
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/runtimedir"
	"github.com/Herrscherd/herrscher/core/localized"
)

var errNoRuntimeLayout = localized.NewSentinel(clitext.HostFaultNoRuntimeDir, "the daemon was started without a runtime directory")

// RuntimeLayout is the per-user directory where a daemon and its clients put
// their sockets and locks. Every function that reaches a socket takes one, so
// the caller decides which directory is in play.
type RuntimeLayout = runtimedir.Layout

// ProductionRuntime is the layout of the user running this process, the one a
// daemon serves and an operator client dials.
func ProductionRuntime() RuntimeLayout {
	return runtimedir.Production()
}

// RuntimeAt is the layout rooted at dir, an absolute path to a private directory.
func RuntimeAt(dir string) (RuntimeLayout, error) {
	return runtimedir.At(dir)
}
