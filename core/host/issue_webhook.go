package host

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/envx"
	"github.com/Herrscherd/herrscher/core/internal/issuetrigger"
	"github.com/Herrscherd/herrscher/core/internal/issuewebhook"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const (
	envWebhookAddr   = "WEBHOOK_ADDR"
	envWebhookSecret = "WEBHOOK_SECRET"

	webhookReadHeaderTimeout = 5 * time.Second
	webhookReadTimeout       = 30 * time.Second
	webhookWriteTimeout      = 30 * time.Second
	webhookIdleTimeout       = 60 * time.Second
	webhookShutdownTimeout   = 5 * time.Second
)

type issueOffer interface {
	Offer(ctx context.Context, target issuetrigger.Target, issue contracts.Issue, texts []string) error
}

type issueWebhookRoutes struct {
	poller  issueOffer
	targets []issuetrigger.Target
}

func (r issueWebhookRoutes) Dispatch(ctx context.Context, event issuewebhook.Event) error {
	for _, target := range r.targets {
		if target.Repo.SameRepo(event.Repo) {
			return r.poller.Offer(ctx, target, event.Issue, event.Texts)
		}
	}
	return nil
}

func issueWebhookSettings(messages *hostMessages) (issuewebhook.Config, error) {
	addr, secret := envx.Get(envWebhookAddr), envx.Get(envWebhookSecret)
	logCleanup(envx.Unset(envWebhookSecret))
	cfg, err := issuewebhook.ParseConfig(addr, secret)
	if err != nil {
		return issuewebhook.Config{}, wrapHost(messages, err, "serve.webhook", map[string]any{detailParam: err.Error()})
	}
	return cfg, nil
}

func startIssueWebhook(ctx context.Context, messages *hostMessages, cfg issuewebhook.Config, dispatch issuewebhook.Dispatcher, log *slog.Logger) (<-chan struct{}, error) {
	stopped := make(chan struct{})
	if !cfg.Enabled() {
		close(stopped)
		return stopped, nil
	}
	var listenConfig net.ListenConfig
	listener, err := listenConfig.Listen(ctx, "tcp", cfg.Addr())
	if err != nil {
		return nil, wrapHost(messages, err, "serve.webhook", map[string]any{detailParam: err.Error()})
	}
	srv := &http.Server{
		Handler:           issuewebhook.NewHandler(cfg, dispatch, log),
		ReadHeaderTimeout: webhookReadHeaderTimeout,
		ReadTimeout:       webhookReadTimeout,
		WriteTimeout:      webhookWriteTimeout,
		IdleTimeout:       webhookIdleTimeout,
		BaseContext:       func(net.Listener) context.Context { return ctx },
	}
	log.Info("issue webhook listening", "addr", cfg.Addr())
	go serveIssueWebhook(ctx, srv, listener, stopped, log)
	return stopped, nil
}

func serveIssueWebhook(ctx context.Context, srv *http.Server, listener net.Listener, stopped chan<- struct{}, log *slog.Logger) {
	defer close(stopped)
	served := make(chan error, 1)
	go func() { served <- srv.Serve(listener) }()
	select {
	case err := <-served:
		if !errors.Is(err, http.ErrServerClosed) {
			log.Error("issue webhook stopped", "err", err)
		}
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), webhookShutdownTimeout)
		defer cancel()
		logCleanupWith(log, srv.Shutdown(shutdownCtx))
		<-served
	}
}

func startIssueWatch(ctx context.Context, messages *hostMessages, webhook issuewebhook.Config, options Options, triggers map[string]config.IssueTriggerConfig, store *state.State, runningHub *hub, sessions *sessionTable, clock func() time.Time, tick time.Duration, log *slog.Logger) (*scheduler, <-chan struct{}, error) {
	issues, err := newIssueTriggers(messages, options, triggers, store, runningHub, sessions, clock)
	if err != nil {
		return nil, nil, err
	}
	webhookStopped, err := startIssueWebhook(ctx, messages, webhook, issueWebhookRoutes{poller: issues.poller, targets: issues.targets}, log)
	if err != nil {
		return nil, nil, err
	}
	return issues.scheduler(store, runningHub, sessions, clock, tick), webhookStopped, nil
}
