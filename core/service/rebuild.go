package service

import (
	"context"
	"time"

	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/localized"
)

// BuildTimeout bounds the build of the daemon binary during a service update.
const BuildTimeout = 5 * time.Minute

// ErrSourceNotSet reports a daemon that does not know the checkout it is built from.
var ErrSourceNotSet = localized.NewSentinel(clitext.HostFaultSourceNotSet, "no source set; run /set source <path> first")

// Daemon is a running daemon that can rebuild its own binary and restart itself.
type Daemon interface {
	Build(ctx context.Context, pull bool) (version string, err error)
	Restart(ctx context.Context) error
}

// RestartError reports a daemon rebuilt at Version that could not restart on its new binary.
type RestartError struct {
	Version string
	Err     error
}

// Error names the version that was built and the restart failure.
func (e *RestartError) Error() string {
	return "restart on the rebuilt version " + e.Version + ": " + e.Err.Error()
}

// Unwrap returns the restart failure.
func (e *RestartError) Unwrap() error { return e.Err }

// Rebuild builds the daemon and restarts it on the new binary, and returns the version it built. A failed build restarts nothing.
func Rebuild(ctx context.Context, daemon Daemon, pull bool) (string, error) {
	version, err := daemon.Build(ctx, pull)
	if err != nil {
		return "", err
	}
	if err := daemon.Restart(ctx); err != nil {
		return "", &RestartError{Version: version, Err: err}
	}
	return version, nil
}

// Installed is the daemon that Config describes, built from the checkout Source names.
type Installed struct {
	Config   Config
	Source   func() string
	Messages *clitext.Messages
	Language func() i18n.Language
}

// Build builds the binary from the checkout, after a pull when pull is set, checks that it runs and returns its version.
func (d Installed) Build(ctx context.Context, pull bool) (string, error) {
	lang := clitext.CallerLanguage(ctx, d.Language)
	source := d.Source()
	if source == "" {
		return "", ErrSourceNotSet
	}
	ctx, cancel := context.WithTimeout(ctx, BuildTimeout)
	defer cancel()
	if pull {
		if err := Pull(ctx, d.Messages, lang, source); err != nil {
			return "", err
		}
	}
	if err := Build(ctx, d.Messages, lang, source, d.Config.BinPath); err != nil {
		return "", err
	}
	if err := Smoke(ctx, d.Messages, lang, d.Config.BinPath); err != nil {
		return "", err
	}
	return SourceVersion(ctx, source), nil
}

// Restart asks the service manager to restart the daemon, without waiting for it.
func (d Installed) Restart(ctx context.Context) error {
	return RestartDetached(ctx, d.Messages, d.Config)
}
