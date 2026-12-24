package issuewebhook

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/localized"
)

const (
	readHeaderTimeout = 5 * time.Second
	readTimeout       = 10 * time.Second
	writeTimeout      = 30 * time.Second
	idleTimeout       = 60 * time.Second
	shutdownTimeout   = 5 * time.Second
)

var (
	// ErrStopped reports a webhook that went down while its context was still running.
	ErrStopped = localized.NewSentinel(clitext.IssueWebhookStopped, "issue webhook stopped")
	// ErrUndeclared reports a webhook the config enables and no forge plugin declares.
	ErrUndeclared = localized.NewSentinel(clitext.IssueWebhookUndeclared, "issue webhook enabled but no forge plugin declares one")
)

// Needs is what the webhook takes from the host. Declared is nil when no forge plugin declares a webhook.
type Needs struct {
	Messages *clitext.Messages
	Config   Config
	Declared *contracts.IssueWebhook
	Trigger  Trigger
	Now      func() time.Time
	Log      *slog.Logger
}

// Server receives the deliveries of the forge on the address of its config.
type Server struct {
	http      *http.Server
	listener  net.Listener
	admission *admission
	log       *slog.Logger
}

// Listen binds the address of the config in needs, which must be enabled.
func Listen(ctx context.Context, needs Needs) (*Server, error) {
	if needs.Declared == nil {
		return nil, ErrUndeclared
	}
	admitted := newAdmission(needs.Trigger, needs.Log)
	served, err := newHTTPServer(ctx, needs, admitted)
	if err != nil {
		return nil, err
	}
	var listening net.ListenConfig
	listener, err := listening.Listen(ctx, "tcp", needs.Config.Addr())
	if err != nil {
		return nil, needs.Messages.CausedFailure(i18n.English, err, clitext.ServeWebhook, nil)
	}
	needs.Log.Info("issue webhook listening", "addr", needs.Config.Addr())
	return &Server{http: served, listener: listener, admission: admitted, log: needs.Log}, nil
}

func newHTTPServer(ctx context.Context, needs Needs, admitted *admission) (*http.Server, error) {
	announced := func(event Event) error { return admitted.admit(ctx, event) }
	routes, err := newHandler(needs.Declared, needs.Config, announced, needs.Log, needs.Now)
	if err != nil {
		return nil, err
	}
	return &http.Server{
		Handler:           routes,
		ReadHeaderTimeout: readHeaderTimeout,
		ReadTimeout:       readTimeout,
		WriteTimeout:      writeTimeout,
		IdleTimeout:       idleTimeout,
		BaseContext:       func(net.Listener) context.Context { return ctx },
	}, nil
}

// Serve answers the deliveries until ctx is done, and returns ErrStopped when the server went down before that.
// Drain must follow it.
func (s *Server) Serve(ctx context.Context) error {
	served := make(chan error, 1)
	go func() { served <- s.http.Serve(s.listener) }()
	var stopped error
	select {
	case stopped = <-served:
	case <-ctx.Done():
	}
	s.shutdown(ctx)
	if stopped == nil {
		stopped = <-served
	}
	if errors.Is(stopped, http.ErrServerClosed) {
		return nil
	}
	s.log.Error("issue webhook stopped", "err", stopped)
	return fmt.Errorf("%w: %w", ErrStopped, stopped)
}

// Drain refuses any further issue and waits for the sessions being opened.
func (s *Server) Drain() { s.admission.close() }

func (s *Server) shutdown(ctx context.Context) {
	bounded, cancel := context.WithTimeout(context.WithoutCancel(ctx), shutdownTimeout)
	defer cancel()
	obs.LogCleanupTo(s.log, s.http.Shutdown(bounded))
}
