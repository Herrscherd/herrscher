// Package attach lets the host open an attached view through a frontend registered by a plugin.
package attach

import (
	"context"
	"errors"
	"log/slog"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/host"
)

// ErrNoFrontend is returned by Current when no frontend has registered.
var ErrNoFrontend = errors.New("attach: no attached frontend is registered")

// Window is the session and text a request opens the attached view on.
type Window struct {
	Session string
	Text    string
}

// Request carries what an attached frontend needs from the serving host.
type Request struct {
	Layout       host.RuntimeLayout
	Instance     string
	Messages     *clitext.Messages
	HostMessages *host.Messages
	Log          *slog.Logger
	Window       *Window
	Captured     func(run func() error) error
	Launch       func(ctx context.Context, name string) []string
}

// Frontend is implemented by a plugin that renders the attached view.
type Frontend interface {
	Attach(ctx context.Context, req Request) error
}

var frontend Frontend

// Register installs the attached frontend; the last registration wins.
func Register(f Frontend) {
	frontend = f
}

// Current returns the registered frontend or ErrNoFrontend.
func Current() (Frontend, error) {
	if frontend == nil {
		return nil, ErrNoFrontend
	}
	return frontend, nil
}
