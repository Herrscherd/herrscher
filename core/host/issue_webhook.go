package host

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"sync"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/envx"
	"github.com/Herrscherd/herrscher/core/internal/issuetrigger"
	"github.com/Herrscherd/herrscher/core/internal/issuewebhook"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const (
	envWebhookAddr = "WEBHOOK_ADDR"

	webhookReadHeaderTimeout = 5 * time.Second
	webhookReadTimeout       = 30 * time.Second
	webhookWriteTimeout      = 30 * time.Second
	webhookIdleTimeout       = 60 * time.Second
	webhookShutdownTimeout   = 5 * time.Second
)

var errIssueWebhookStopped = errors.New("issue webhook stopped")

type issueOffer interface {
	Offer(target issuetrigger.Target, issue contracts.Issue, texts []string) (func(context.Context) error, error)
}

type issueWebhookRoutes struct {
	poller  issueOffer
	targets []issuetrigger.Target
	ctx     context.Context
	opening *sync.WaitGroup
	log     *slog.Logger
}

func (r issueWebhookRoutes) Dispatch(event issuewebhook.Event) error {
	for _, target := range r.targets {
		if !target.Repo.SameRepo(event.Repo) {
			continue
		}
		run, err := r.poller.Offer(target, event.Issue, event.Texts)
		if err != nil || run == nil {
			return err
		}
		r.opening.Go(func() { r.open(run, event) })
		return nil
	}
	return nil
}

func (r issueWebhookRoutes) open(run func(context.Context) error, event issuewebhook.Event) {
	if err := run(r.ctx); err != nil {
		r.log.Error("issue webhook: session not opened", "repo", event.Repo.String(), "number", event.Issue.Ref.Number(), "err", err)
	}
}

func issueWebhookSettings(messages *hostMessages) (issuewebhook.Config, error) {
	cfg, err := issuewebhook.ParseConfig(envx.Get(envWebhookAddr), webhookSecret())
	if err != nil {
		return issuewebhook.Config{}, wrapHost(messages, err, "serve.webhook", map[string]any{detailParam: err.Error()})
	}
	return cfg, nil
}

type issueIntake struct {
	sched      *scheduler
	background sync.WaitGroup
	opening    sync.WaitGroup
}

func (i *issueIntake) start(ctx context.Context, stopHub context.CancelCauseFunc, messages *hostMessages, options Options, triggers map[string]config.IssueTriggerConfig, store *state.State, runningHub *hub, sessions *sessionTable, clock func() time.Time, tick time.Duration, log *slog.Logger) error {
	webhook, err := issueWebhookSettings(messages)
	if err != nil {
		return err
	}
	issues, err := newIssueTriggers(messages, options, triggers, store, runningHub, sessions, clock)
	if err != nil {
		return err
	}
	if err := releaseOrphanClaims(store, log); err != nil {
		return err
	}
	i.sched = issues.scheduler(store, runningHub, sessions, clock, tick)
	routes := issueWebhookRoutes{poller: issues.poller, targets: issues.targets, ctx: ctx, opening: &i.opening, log: log}
	fail := func(cause error) { stopHub(fmt.Errorf("%w: %w", errIssueWebhookStopped, cause)) }
	return startIssueWebhook(ctx, messages, webhook, routes, fail, i, log)
}

func releaseOrphanClaims(store *state.State, log *slog.Logger) error {
	for _, claim := range store.IssueClaims() {
		if store.SessionNamed(claim.Session) {
			continue
		}
		if err := store.ReleaseIssue(claim.Repo, claim.Number); err != nil {
			return fmt.Errorf("issue trigger %s: release #%d: %w", claim.Repo, claim.Number, err)
		}
		log.Info("issue trigger: released a claim whose session never opened", "repo", claim.Repo, "number", claim.Number)
	}
	return nil
}

func (i *issueIntake) startScheduler(ctx context.Context) {
	i.background.Add(1)
	go func() {
		defer i.background.Done()
		i.sched.Run(ctx)
	}()
}

func (i *issueIntake) wait() {
	i.background.Wait()
}

func startIssueWebhook(ctx context.Context, messages *hostMessages, cfg issuewebhook.Config, dispatch issuewebhook.Dispatcher, fail func(error), intake *issueIntake, log *slog.Logger) error {
	if !cfg.Enabled() {
		return nil
	}
	var listenConfig net.ListenConfig
	listener, err := listenConfig.Listen(ctx, "tcp", cfg.Addr())
	if err != nil {
		return wrapHost(messages, err, "serve.webhook", map[string]any{detailParam: err.Error()})
	}
	srv := &http.Server{
		Handler:           issuewebhook.NewHandler(cfg, dispatch, log, time.Now),
		ReadHeaderTimeout: webhookReadHeaderTimeout,
		ReadTimeout:       webhookReadTimeout,
		WriteTimeout:      webhookWriteTimeout,
		IdleTimeout:       webhookIdleTimeout,
		BaseContext:       func(net.Listener) context.Context { return ctx },
	}
	log.Info("issue webhook listening", "addr", cfg.Addr())
	intake.background.Add(1)
	go func() {
		defer intake.background.Done()
		serveIssueWebhook(ctx, srv, listener, &intake.opening, fail, log)
	}()
	return nil
}

func serveIssueWebhook(ctx context.Context, srv *http.Server, listener net.Listener, opening *sync.WaitGroup, fail func(error), log *slog.Logger) {
	served := make(chan error, 1)
	go func() { served <- srv.Serve(listener) }()
	var serveErr error
	select {
	case serveErr = <-served:
	case <-ctx.Done():
	}
	shutdownIssueWebhook(srv, log)
	if serveErr == nil {
		serveErr = <-served
	}
	if !errors.Is(serveErr, http.ErrServerClosed) {
		log.Error("issue webhook stopped", "err", serveErr)
		fail(serveErr)
	}
	opening.Wait()
}

func shutdownIssueWebhook(srv *http.Server, log *slog.Logger) {
	shutdownCtx, cancel := context.WithTimeout(context.Background(), webhookShutdownTimeout)
	defer cancel()
	logCleanupWith(log, srv.Shutdown(shutdownCtx))
}

func webhookFailure(ctx context.Context) error {
	if cause := context.Cause(ctx); errors.Is(cause, errIssueWebhookStopped) {
		return cause
	}
	return nil
}
