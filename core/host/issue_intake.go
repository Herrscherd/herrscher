package host

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/envx"
	"github.com/Herrscherd/herrscher/core/forgeport"
	"github.com/Herrscherd/herrscher/core/internal/issuetrigger"
	"github.com/Herrscherd/herrscher/core/internal/issuewebhook"
	"github.com/Herrscherd/herrscher/core/startupsecret"
)

const envWebhookAddr = "WEBHOOK_ADDR"

func issueWebhookSettings(messages *clitext.Messages) (issuewebhook.Config, error) {
	cfg, err := issuewebhook.ParseConfig(envx.Get(envWebhookAddr), startupsecret.WebhookSecret.Value(startupsecret.WebhookSecretVar))
	if err != nil {
		return issuewebhook.Config{}, messages.CausedFailure(i18n.English, err, clitext.ServeWebhook, nil)
	}
	return cfg, nil
}

func checkedIssueTriggerTargets(messages *clitext.Messages, triggers map[string]config.IssueTriggerConfig) ([]issuetrigger.Target, error) {
	targets, err := issuetrigger.Targets(triggers)
	if err != nil {
		return nil, messages.CausedFailure(i18n.English, err, clitext.ServeIssueTrigger, nil)
	}
	return targets, nil
}

func openIssueIntake(ctx context.Context, stopHub context.CancelCauseFunc, background *sync.WaitGroup, webhook issuewebhook.Config, needs issuetrigger.Needs) (*issuetrigger.Poller, error) {
	trigger := issuetrigger.NewPoller(needs)
	if err := trigger.ReleaseOrphans(); err != nil {
		return nil, err
	}
	if !webhook.Enabled() {
		return trigger, nil
	}
	server, err := listenForIssues(ctx, needs.Messages, webhook, trigger, needs.Log)
	if err != nil {
		return nil, err
	}
	background.Go(func() {
		if err := server.Serve(ctx); err != nil {
			stopHub(err)
		}
		server.Drain()
	})
	return trigger, nil
}

func listenForIssues(ctx context.Context, messages *clitext.Messages, webhook issuewebhook.Config, trigger issuewebhook.Trigger, log *slog.Logger) (*issuewebhook.Server, error) {
	return issuewebhook.Listen(ctx, issuewebhook.Needs{
		Messages: messages,
		Config:   webhook,
		Declared: declaredIssueWebhook(),
		Trigger:  trigger,
		Now:      time.Now,
		Log:      log,
	})
}

func declaredIssueWebhook() *contracts.IssueWebhook {
	declaration := forgeport.Declaration()
	if declaration == nil {
		return nil
	}
	return declaration.Webhook
}

func webhookFailure(ctx context.Context) error {
	if cause := context.Cause(ctx); errors.Is(cause, issuewebhook.ErrStopped) {
		return cause
	}
	return nil
}
