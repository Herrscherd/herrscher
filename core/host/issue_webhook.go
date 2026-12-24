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
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/envx"
	"github.com/Herrscherd/herrscher/core/forgeport"
	"github.com/Herrscherd/herrscher/core/internal/issuetrigger"
	"github.com/Herrscherd/herrscher/core/internal/issuewebhook"
	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/localized"
)

const (
	envWebhookAddr = "WEBHOOK_ADDR"

	webhookReadHeaderTimeout = 5 * time.Second
	webhookReadTimeout       = 10 * time.Second
	webhookWriteTimeout      = 30 * time.Second
	webhookIdleTimeout       = 60 * time.Second
	webhookShutdownTimeout   = 5 * time.Second
)

var (
	errIssueWebhookStopped = localized.NewSentinel(clitext.HostFaultIssueWebhookStopped, "issue webhook stopped")
	errOrphanClaimRelease  = localized.NewSentinel(clitext.HostFaultOrphanClaimRelease, "issue trigger could not release a claim")
	errWebhookUndeclared   = localized.NewSentinel(clitext.HostFaultIssueWebhookUndeclared, "issue webhook enabled but no forge plugin declares one")
)

type issueOffer interface {
	Offer(target issuetrigger.Target, issue contracts.Issue, texts []string) (func(context.Context) error, error)
}

type webhookOpenings struct {
	mu     sync.RWMutex
	closed bool
	wg     sync.WaitGroup
}

func (o *webhookOpenings) admit(claim func() (func(), error)) error {
	o.mu.RLock()
	defer o.mu.RUnlock()
	if o.closed {
		return issuewebhook.ErrUnavailable
	}
	o.wg.Go(func() {
		if open, err := claim(); err == nil && open != nil {
			open()
		}
	})
	return nil
}

func (o *webhookOpenings) close() {
	o.mu.Lock()
	o.closed = true
	o.mu.Unlock()
	o.wg.Wait()
}

type issueWebhookRoutes struct {
	poller  issueOffer
	targets []issuetrigger.Target
	opening *webhookOpenings
	log     *slog.Logger
}

type routedDispatch func(issuewebhook.Event) error

func (f routedDispatch) Dispatch(event issuewebhook.Event) error {
	return f(event)
}

func (r issueWebhookRoutes) bind(ctx context.Context) issuewebhook.Dispatcher {
	return routedDispatch(func(event issuewebhook.Event) error {
		return r.dispatch(ctx, event)
	})
}

func (r issueWebhookRoutes) dispatch(ctx context.Context, event issuewebhook.Event) error {
	for _, target := range r.targets {
		if !target.Repo.SameRepo(event.Repo) {
			continue
		}
		return r.opening.admit(func() (func(), error) {
			run, err := r.poller.Offer(target, event.Issue, event.Texts)
			if errors.Is(err, issuetrigger.ErrNotOffered) {
				return nil, nil
			}
			if err != nil {
				r.log.Warn("issue webhook: offer failed, the next read retries the issue", "repo", target.Repo.String(), "number", event.Issue.Ref.Number(), "err", err)
				return nil, err
			}
			return func() { r.open(ctx, run, event) }, nil
		})
	}
	return nil
}

func (r issueWebhookRoutes) open(ctx context.Context, run func(context.Context) error, event issuewebhook.Event) {
	if err := run(ctx); err != nil {
		r.log.Error("issue webhook: session not opened", "repo", event.Repo.String(), "number", event.Issue.Ref.Number(), "err", err)
	}
}

func issueWebhookSettings(messages *clitext.Messages) (issuewebhook.Config, error) {
	cfg, err := issuewebhook.ParseConfig(envx.Get(envWebhookAddr), webhookSecret())
	if err != nil {
		return issuewebhook.Config{}, messages.CausedFailure(i18n.English, err, clitext.ServeWebhook, nil)
	}
	return cfg, nil
}

func hubPreflight(messages *clitext.Messages, options Options) (issuewebhook.Config, error) {
	if options.Runtime.Dir() == "" {
		return issuewebhook.Config{}, errNoRuntimeLayout
	}
	return issueWebhookSettings(messages)
}

type issueIntake struct {
	sched      *scheduler
	background sync.WaitGroup
	opening    webhookOpenings
}

func (i *issueIntake) start(ctx context.Context, stopHub context.CancelCauseFunc, webhook issuewebhook.Config, messages *clitext.Messages, options Options, targets []issuetrigger.Target, store *state.State, runningHub *hub, sessions *sessionTable, clock func() time.Time, tick time.Duration, log *slog.Logger, forges *connectorHost) error {
	issues := newIssueTriggers(messages, options, targets, store, runningHub, sessions, clock, forges)
	if err := releaseOrphanClaims(store, log); err != nil {
		return err
	}
	i.sched = issues.scheduler(store, runningHub, sessions, clock, tick)
	routes := issueWebhookRoutes{poller: issues.poller, targets: issues.targets, opening: &i.opening, log: log}
	fail := func(cause error) { stopHub(fmt.Errorf("%w: %w", errIssueWebhookStopped, cause)) }
	return startIssueWebhook(ctx, messages, webhook, routes.bind(ctx), fail, i, log)
}

func releaseOrphanClaims(store *state.State, log *slog.Logger) error {
	for _, claim := range store.IssueClaims() {
		if store.SessionNamed(claim.Session) {
			continue
		}
		if err := store.ReleaseIssue(claim.Repo, claim.Number); err != nil {
			return fmt.Errorf("%w %s #%d: %w", errOrphanClaimRelease, claim.Repo, claim.Number, err)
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

func startIssueWebhook(ctx context.Context, messages *clitext.Messages, cfg issuewebhook.Config, dispatch issuewebhook.Dispatcher, fail func(error), intake *issueIntake, log *slog.Logger) error {
	if !cfg.Enabled() {
		return nil
	}
	declaration := forgeport.Declaration()
	if declaration == nil || declaration.Webhook == nil {
		return errWebhookUndeclared
	}
	srv, err := newWebhookServer(ctx, cfg, declaration.Webhook, dispatch, log)
	if err != nil {
		return err
	}
	var listenConfig net.ListenConfig
	listener, err := listenConfig.Listen(ctx, "tcp", cfg.Addr())
	if err != nil {
		return messages.CausedFailure(i18n.English, err, clitext.ServeWebhook, nil)
	}
	log.Info("issue webhook listening", "addr", cfg.Addr())
	intake.background.Add(1)
	go func() {
		defer intake.background.Done()
		serveIssueWebhook(ctx, srv, listener, &intake.opening, fail, log)
	}()
	return nil
}

func newWebhookServer(ctx context.Context, cfg issuewebhook.Config, webhook *contracts.IssueWebhook, dispatch issuewebhook.Dispatcher, log *slog.Logger) (*http.Server, error) {
	handler, err := issuewebhook.NewHandler(webhook, cfg, dispatch, log, time.Now)
	if err != nil {
		return nil, err
	}
	return &http.Server{
		Handler:           handler,
		ReadHeaderTimeout: webhookReadHeaderTimeout,
		ReadTimeout:       webhookReadTimeout,
		WriteTimeout:      webhookWriteTimeout,
		IdleTimeout:       webhookIdleTimeout,
		BaseContext:       func(net.Listener) context.Context { return ctx },
	}, nil
}

func serveIssueWebhook(ctx context.Context, srv *http.Server, listener net.Listener, opening *webhookOpenings, fail func(error), log *slog.Logger) {
	served := make(chan error, 1)
	go func() { served <- srv.Serve(listener) }()
	var serveErr error
	select {
	case serveErr = <-served:
	case <-ctx.Done():
	}
	shutdownIssueWebhook(ctx, srv, log)
	if serveErr == nil {
		serveErr = <-served
	}
	if !errors.Is(serveErr, http.ErrServerClosed) {
		log.Error("issue webhook stopped", "err", serveErr)
		fail(serveErr)
	}
	opening.close()
}

func shutdownIssueWebhook(ctx context.Context, srv *http.Server, log *slog.Logger) {
	shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), webhookShutdownTimeout)
	defer cancel()
	obs.LogCleanupTo(log, srv.Shutdown(shutdownCtx))
}

func webhookFailure(ctx context.Context) error {
	if cause := context.Cause(ctx); errors.Is(cause, errIssueWebhookStopped) {
		return cause
	}
	return nil
}
