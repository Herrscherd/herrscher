package host

import (
	"context"
	"errors"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/approval/approvaldesk"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/sessionmove"
	"github.com/Herrscherd/herrscher/core/localized"
)

type moveCheckView struct {
	Session         string                   `json:"session"`
	Host            string                   `json:"host"`
	Possible        bool                     `json:"possible"`
	AfterTurn       bool                     `json:"afterTurn"`
	Reason          string                   `json:"reason,omitempty"`
	Message         string                   `json:"message,omitempty"`
	Uncommitted     *sessionmove.Uncommitted `json:"uncommitted,omitempty"`
	PendingApproval bool                     `json:"pendingApproval,omitempty"`
}

func (d moveDeps) check(ctx context.Context, input contracts.Input) (contracts.Result, error) {
	order, err := moveRequest(input)
	if err != nil {
		return contracts.Result{}, err
	}
	name, destination := order.session, order.host
	view := moveCheckView{Session: name, Host: hostLabel(destination), Possible: true}
	afterTurn, refusal := d.probe(ctx, name, destination, input.Bool(paramMoveWait))
	view.AfterTurn = afterTurn
	if refusal != nil {
		view.Possible = false
		view.Reason = moveReasonKey(refusal)
		view.Message = LocalizeError(d.messages, namedSessionLanguage(d.store, name, d.lang()), refusal).Error()
	}
	if sess, found := d.store.FindSession(name); found && d.checkWriter(ctx, sess) == nil {
		view.Uncommitted = uncommittedOf(ctx, sess.Host, sess.Worktree)
		view.PendingApproval = d.awaiting(name)
	}
	return cli.Rendered(view, func(messages *clitext.Messages, lang i18n.Language) (string, error) {
		return checkText(messages, lang, view), nil
	}), nil
}

func checkText(messages *clitext.Messages, lang i18n.Language, view moveCheckView) string {
	text := messages.For(lang)
	switch {
	case !view.Possible:
		return view.Message
	case view.AfterTurn:
		return text.Text(clitext.SessionMoveCheckDeferred, clitext.Params{
			clitext.ParamName: view.Session,
			clitext.ParamHost: view.Host,
		})
	}
	return text.Text(clitext.SessionMoveCheckPossible, clitext.Params{
		clitext.ParamName: view.Session,
		clitext.ParamHost: view.Host,
	})
}

func uncommittedOf(ctx context.Context, host, worktree string) *sessionmove.Uncommitted {
	if host != "" || worktree == "" {
		return nil
	}
	carried, err := sessionmove.ReadUncommitted(ctx, worktree)
	if err != nil {
		return nil
	}
	return &carried
}

func (d moveDeps) probe(ctx context.Context, name, destination string, wait bool) (bool, error) {
	sess, err := d.admit(ctx, name, destination)
	if err != nil {
		return false, err
	}
	if authz.PrincipalFrom(ctx).Session == name {
		return true, d.runs.accepts(name)
	}
	release, idle := d.claim(name)
	if !idle {
		if wait {
			return true, nil
		}
		return false, errMoveBusy
	}
	release()
	_, unplace, err := d.place(ctx, sess, destination)
	if err != nil {
		return false, err
	}
	defer unplace()
	return false, d.account(ctx, sess, destination)
}

func (r *moveRuns) accepts(name string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed {
		return errMoveStopping
	}
	if r.pending[name] {
		return errMovePending
	}
	return nil
}

func awaitingApprovals(desk *approvaldesk.Desk) func(session string) bool {
	return func(session string) bool {
		if desk == nil {
			return false
		}
		waiting := desk.Waiting()
		for index := range waiting {
			if waiting[index].Session == session {
				return true
			}
		}
		return false
	}
}

func moveReasonKey(err error) string {
	var keyed interface{ Key() localized.Key }
	if errors.As(err, &keyed) {
		return string(keyed.Key())
	}
	return ""
}
