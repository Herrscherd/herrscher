package host

import (
	"context"
	"log/slog"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/forge"
)

type prReviewerView struct {
	Account string `json:"account"`
	State   string `json:"state"`
	Stale   bool   `json:"stale"`
}

type prReviewersView struct {
	Known     bool             `json:"known"`
	Reviewers []prReviewerView `json:"reviewers"`
}

type prUnknownReviewersView struct {
	Known bool `json:"known"`
}

func (p sessionPRs) reviewersLeaf(name func(string) contracts.Name) contracts.LeafNode {
	return contracts.Leaf(name(verbPRReviewers), contracts.EffectRead, p.reviewers).Bound(sessionPRForgeLimit).Sessions(contracts.SessionAll).Role(contracts.RoleViewer).SessionParam(paramName).
		Param(paramName, clitext.CmdParamSessionName, true)
}

func (p sessionPRs) reviewers(ctx context.Context, input contracts.Input) (contracts.Result, error) {
	ctx, cancel := context.WithTimeout(ctx, p.forgeLimit)
	defer cancel()
	target, err := p.target(ctx, input.Get(paramName), contracts.EffectRead)
	if err != nil {
		return contracts.Result{}, err
	}
	lister, ok := target.forge.(contracts.PullRequestReviewerLister)
	if !ok {
		return unknownReviewers(target), nil
	}
	reviewers, err := lister.PullRequestReviewers(ctx, target.ref)
	if err != nil {
		return contracts.Result{}, p.failure(target.language, err)
	}
	return cli.Rendered(reviewersView(reviewers), func(messages *clitext.Messages, _ i18n.Language) (string, error) {
		return reviewersText(messages, target, reviewers)
	}), nil
}

func reviewersText(messages *clitext.Messages, target prTarget, reviewers []contracts.PullRequestReviewer) (string, error) {
	if len(reviewers) == 0 {
		return messages.Text(target.language, clitext.SessionPRReviewersEmpty, clitext.Params{clitext.ParamNumber: target.ref.Number()})
	}
	lines := make([]string, 0, len(reviewers))
	for _, reviewer := range reviewers {
		key := clitext.Key(clitext.SessionPRReviewer)
		if reviewer.Stale() {
			key = clitext.Key(clitext.SessionPRReviewerStale)
		}
		line, err := messages.Text(target.language, key, clitext.Params{
			clitext.ParamAccount: escapeLine(reviewer.Account()),
			clitext.ParamState:   reviewer.State().String(),
		})
		if err != nil {
			return "", err
		}
		lines = append(lines, line)
	}
	return strings.Join(lines, "\n"), nil
}

func unknownReviewers(target prTarget) contracts.Result {
	return cli.Rendered(prUnknownReviewersView{Known: false}, func(messages *clitext.Messages, _ i18n.Language) (string, error) {
		return messages.Text(target.language, clitext.SessionPRReviewersUnknown, clitext.Params{clitext.ParamNumber: target.ref.Number()})
	})
}

func reviewersView(reviewers []contracts.PullRequestReviewer) prReviewersView {
	view := prReviewersView{Known: true, Reviewers: make([]prReviewerView, 0, len(reviewers))}
	for _, reviewer := range reviewers {
		view.Reviewers = append(view.Reviewers, prReviewerView{Account: reviewer.Account(), State: reviewer.State().String(), Stale: reviewer.Stale()})
	}
	return view
}

func (p sessionPRs) observeReviewers(ctx context.Context, remote contracts.Forge, pull contracts.PullRequest, names ...string) {
	stale := p.staleReviewers(names, pull.Revision)
	if len(stale) == 0 {
		return
	}
	snapshot := readReviewers(ctx, remote, pull)
	for _, name := range stale {
		if err := p.store.RecordPullRequestReviewers(name, snapshot); err != nil {
			slog.Warn("session pull request reviewers not saved", "session", name, "err", err)
		}
	}
}

func (p sessionPRs) staleReviewers(names []string, revision contracts.Revision) []string {
	stale := make([]string, 0, len(names))
	for _, name := range names {
		if sess, ok := p.store.FindSession(name); ok && sess.PullRequestReviewers.CurrentFor(revision) {
			continue
		}
		stale = append(stale, name)
	}
	return stale
}

func readReviewers(ctx context.Context, remote contracts.Forge, pull contracts.PullRequest) forge.PullRequestReviewers {
	unknown := forge.PullRequestReviewers{Revision: pull.Revision}
	lister, ok := remote.(contracts.PullRequestReviewerLister)
	if !ok {
		return unknown
	}
	ctx, cancel := context.WithTimeout(ctx, sessionPRForgeLimit)
	defer cancel()
	reviewers, err := lister.PullRequestReviewers(ctx, pull.Ref)
	if err != nil {
		if ctx.Err() == nil {
			slog.Warn("session pull request reviewers not read", "err", err)
		}
		return unknown
	}
	return forge.PullRequestReviewers{Revision: pull.Revision, Known: true, Reviewers: stateReviewers(reviewers)}
}

func stateReviewers(reviewers []contracts.PullRequestReviewer) []forge.PullRequestReviewer {
	out := make([]forge.PullRequestReviewer, 0, len(reviewers))
	for _, reviewer := range reviewers {
		out = append(out, forge.PullRequestReviewer{Account: reviewer.Account(), State: reviewer.State(), Stale: reviewer.Stale()})
	}
	return out
}

func (w *prWatcher) observeReviewers(ctx context.Context, group *prGroup, names []string, pull contracts.PullRequest) {
	w.watches.Add(1)
	go func() {
		defer w.watches.Done()
		w.prs.observeReviewers(ctx, group.forge, pull, names...)
	}()
}
