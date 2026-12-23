package host

import (
	"context"
	"log/slog"
	"sync"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

type refreshLocks struct {
	mu    sync.Mutex
	slots map[string]chan struct{}
}

func newRefreshLocks() *refreshLocks {
	return &refreshLocks{slots: make(map[string]chan struct{})}
}

func (l *refreshLocks) acquire(ctx context.Context, name string) (func(), error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	slot := l.slot(name)
	select {
	case slot <- struct{}{}:
		if err := ctx.Err(); err != nil {
			<-slot
			return nil, err
		}
		return func() { <-slot }, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (l *refreshLocks) slot(name string) chan struct{} {
	l.mu.Lock()
	defer l.mu.Unlock()
	slot, ok := l.slots[name]
	if !ok {
		slot = make(chan struct{}, 1)
		l.slots[name] = slot
	}
	return slot
}

func (p sessionPRs) status(ctx context.Context, input contracts.Input) (contracts.Result, error) {
	ctx, cancel := context.WithTimeout(ctx, p.forgeLimit)
	defer cancel()
	result, err := p.readStatus(ctx, input)
	return result, p.retryOnDeadline(ctx, input.Get(paramName), err)
}

func (p sessionPRs) readStatus(ctx context.Context, input contracts.Input) (contracts.Result, error) {
	target, err := p.target(ctx, input.Get(paramName), contracts.EffectRead)
	if err != nil {
		return contracts.Result{}, err
	}
	pullRequest, unrecorded, err := p.statusRead(ctx, target)
	if err != nil {
		return contracts.Result{}, err
	}
	sess, err := p.session(target.name)
	if err != nil {
		return contracts.Result{}, err
	}
	review := p.store.SettleAgentReview(sess.AgentReview)
	status := prStatusView{
		Number:     target.ref.Number(),
		Title:      pullRequest.Title,
		URL:        pullRequest.URL,
		State:      clitext.PullRequestStateID(pullRequest.State),
		Draft:      pullRequest.Draft,
		Merge:      pullRequest.Merge.String(),
		Head:       pullRequest.Head,
		Author:     pullRequest.Author.Login,
		Base:       pullRequest.Base,
		HeadSHA:    pullRequest.HeadSHA.String(),
		Unrecorded: unrecorded,
		Review:     reviewViewOf(review, pullRequest.HeadSHA.String()),
	}
	return cli.Rendered(status, func(messages *clitext.Messages, _ i18n.Language) (string, error) {
		return p.statusText(messages, target, pullRequest, review, unrecorded)
	}), nil
}

func (p sessionPRs) statusText(messages *clitext.Messages, target prTarget, pullRequest contracts.PullRequest, review *state.AgentReview, unrecorded bool) (string, error) {
	stateText, err := p.stateWord(target.language, pullRequest.State)
	if err != nil {
		return "", err
	}
	mergeText, err := p.mergeWord(target.language, pullRequest.Merge)
	if err != nil {
		return "", err
	}
	text, err := messages.Text(target.language, clitext.SessionPRStatus, clitext.Params{
		clitext.ParamNumber: target.ref.Number(),
		clitext.ParamState:  stateText,
		clitext.ParamMerge:  mergeText,
		clitext.ParamTitle:  escapeLine(pullRequest.Title),
		clitext.ParamHead:   escapeLine(pullRequest.Head),
		clitext.ParamBase:   escapeLine(pullRequest.Base),
		clitext.ParamURL:    escapeLine(pullRequest.URL),
	})
	if err != nil {
		return "", err
	}
	reviewText, err := p.reviewText(target.language, review, pullRequest.HeadSHA.String())
	if err != nil {
		return "", err
	}
	if reviewText != "" {
		text += "\n" + reviewText
	}
	if unrecorded {
		notice, err := p.unrecordedNotice(messages, target)
		if err != nil {
			return "", err
		}
		text += "\n" + notice
	}
	return text, nil
}

func (p sessionPRs) statusRead(ctx context.Context, target prTarget) (contracts.PullRequest, bool, error) {
	if pullRequest, ok := p.sightings.fresh(target.name, target.ref); ok {
		return pullRequest, false, nil
	}
	return p.refresh(ctx, target)
}

func (p sessionPRs) refresh(ctx context.Context, target prTarget) (contracts.PullRequest, bool, error) {
	ctx, cancel := context.WithTimeout(ctx, p.forgeLimit)
	defer cancel()
	release, err := p.refreshes.acquire(ctx, target.name)
	if err != nil {
		return contracts.PullRequest{}, false, p.failure(target.language, err)
	}
	defer release()
	pullRequest, err := target.forge.PullRequest(ctx, target.ref, contracts.Revision(""))
	if err != nil {
		return contracts.PullRequest{}, false, p.failure(target.language, err)
	}
	record := state.NewPullRequestRecord(target.ref.Number(), pullRequest)
	if err := p.recordPullRequest(target.name, record); err != nil {
		slog.Warn("session pull request state not saved", "session", target.name, "err", err)
		return pullRequest, true, nil
	}
	p.observeReviewers(ctx, target.forge, pullRequest, target.name)
	return pullRequest, false, nil
}

func (p sessionPRs) unrecordedNotice(messages *clitext.Messages, target prTarget) (string, error) {
	return messages.Text(target.language, clitext.SessionPRRefreshUnrecorded, clitext.Params{
		clitext.ParamName:   escapeLine(target.name),
		clitext.ParamNumber: target.ref.Number(),
	})
}
