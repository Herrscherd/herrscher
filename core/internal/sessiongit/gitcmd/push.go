package gitcmd

import (
	"context"
	"errors"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/checkout"
	"github.com/Herrscherd/herrscher/core/internal/sessiongit"
	"github.com/Herrscherd/herrscher/core/localized"
	"github.com/Herrscherd/herrscher/core/termpaint"
)

type pushView struct {
	Session  string   `json:"session"`
	Branch   string   `json:"branch"`
	Upstream string   `json:"upstream"`
	Pushed   int      `json:"pushed"`
	Warnings []string `json:"warnings,omitempty"`
}

func (c commands) push(ctx context.Context, input command.Input) (contracts.Result, error) {
	name := input.Get(paramName)
	pushed, err := c.sendBranch(ctx, name)
	if err != nil {
		return contracts.Result{}, c.explainPush(ctx, err, nameParams(name))
	}
	view := pushView{Session: name, Branch: pushed.Branch, Upstream: pushed.Upstream, Pushed: pushed.Commits}
	if pushed.StaleOriginHead {
		warning, textErr := c.Messages.Text(c.language(ctx), clitext.SessionPushStaleOriginHead, nil)
		if textErr != nil {
			return contracts.Result{}, textErr
		}
		view.Warnings = append(view.Warnings, warning)
	}
	return marshaled(view)
}

func (c commands) sendBranch(ctx context.Context, name string) (sessiongit.Pushed, error) {
	session, err := sessiongit.Find(c.Sessions, name)
	if err != nil {
		return sessiongit.Pushed{}, err
	}
	return sessiongit.Push(ctx, session, c.PushLimit)
}

func (c commands) explainPush(ctx context.Context, err error, params clitext.Params) error {
	reason := checkout.Reason(err)
	if reason == nil || !errors.Is(err, sessiongit.ErrPushFailed) {
		return c.explain(ctx, err, params, pushPhrases())
	}
	return localized.WrapDetailed(c.Messages, c.language(ctx), err, clitext.SessionPushFailed, params, func(language i18n.Language) string {
		return termpaint.Escape(c.Messages.CauseDetail(language, reason)).String()
	})
}

func pushPhrases() []phrase {
	return append(
		checkoutPhrases(),
		phrase{sessiongit.ErrPushBase, clitext.SessionPushBase},
		phrase{sessiongit.ErrPushForbidden, clitext.SessionPushForbidden},
		phrase{sessiongit.ErrPushNoOrigin, clitext.SessionPushNoOrigin},
		phrase{sessiongit.ErrPushRejected, clitext.SessionPushRejected},
		phrase{sessiongit.ErrPushRedirected, clitext.SessionPushRedirected},
		phrase{sessiongit.ErrPushFailed, clitext.SessionPushFailed},
	)
}
