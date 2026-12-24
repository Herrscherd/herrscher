package host

import (
	"errors"

	"github.com/Herrscherd/herrscher-contracts/i18n"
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

func ensureRuntimeDir(messages *clitext.Messages, layout runtimedir.Layout, path string) error {
	return runtimeDirError(messages, layout.Check(path))
}

func runtimeDirError(messages *clitext.Messages, err error) error {
	unsafe, ok := errors.AsType[*runtimedir.UnsafeError](err)
	if !ok {
		return err
	}
	return messages.CausedFailure(i18n.English, err, runtimeDirKey(unsafe.Kind), map[string]any{clitext.ParamVaultPath: unsafe.Path})
}

func runtimeDirKey(kind runtimedir.Kind) clitext.Key {
	switch kind {
	case runtimedir.KindSymlink:
		return clitext.RuntimeUnsafeDirSymlink
	case runtimedir.KindForeignOwner:
		return clitext.RuntimeUnsafeDirForeignOwner
	case runtimedir.KindOpenAccess:
		return clitext.RuntimeUnsafeDirOpenAccess
	case runtimedir.KindNotDir, runtimedir.KindOther:
		return clitext.RuntimeUnsafeDir
	}
	return clitext.RuntimeUnsafeDir
}
