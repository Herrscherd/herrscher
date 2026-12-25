// Package daemonsocket is the daemon side of its local command sockets: it claims them, answers the commands that arrive
// on them and removes their files.
package daemonsocket

import (
	"context"
	"net"

	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/daemonlink"
	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/internal/runtimedir"
	"github.com/Herrscherd/herrscher/core/localized"
)

var errTaken = localized.NewSentinel(clitext.HostFaultSocketTaken, "another daemon already answers on this socket (same instance, another state file): stop it or pass --instance")

// TakenError reports a socket on which another daemon already answers.
type TakenError struct {
	Path string
}

func (e *TakenError) Error() string {
	return e.Phrase(clitext.NewMessages(), i18n.English)
}

// Phrase returns the refusal in lang.
func (e *TakenError) Phrase(messages *clitext.Messages, lang i18n.Language) string {
	return messages.CausedText(lang, errTaken, clitext.DaemonSocketTaken, clitext.Params{clitext.ParamPath: e.Path})
}

func (e *TakenError) Unwrap() error { return errTaken }

// Listen opens the socket at path for its owner alone, in place of a file that a dead daemon left there. It fails with a
// TakenError when another daemon answers on it.
func Listen(ctx context.Context, layout runtimedir.Layout, path string) (net.Listener, error) {
	if err := EnsureFree(ctx, layout, path); err != nil {
		return nil, err
	}
	if err := layout.Check(path); err != nil {
		return nil, err
	}
	return listen(ctx, path)
}

// EnsureFree fails with a TakenError for the first of paths on which a daemon answers.
func EnsureFree(ctx context.Context, layout runtimedir.Layout, paths ...string) error {
	for _, path := range paths {
		conn, err := daemonlink.Dial(ctx, layout, path)
		if err != nil {
			continue
		}
		obs.LogCleanup(conn.Close())
		return &TakenError{Path: path}
	}
	return nil
}
