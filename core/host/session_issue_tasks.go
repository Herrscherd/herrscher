package host

import (
	"context"
	"log/slog"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/tasklist"
)

const issueTasksEvery = 15 * time.Minute

type issueTaskKey struct {
	repo   string
	number int
}

func (w *prWatcher) readIssueTasks(ctx context.Context) {
	now := w.clock.Now()
	if now.Before(w.limit.Until()) {
		return
	}
	for _, claim := range w.store.IssueClaims() {
		if ctx.Err() != nil {
			return
		}
		key := issueTaskKey{repo: claim.Repo, number: claim.Number}
		if last, ok := w.issueReads[key]; ok && now.Sub(last) < issueTasksEvery {
			continue
		}
		if !w.liveSession(claim.Session) {
			continue
		}
		w.issueReads[key] = now
		if err := w.readIssueTask(ctx, claim); err != nil && ctx.Err() == nil {
			slog.Debug("session issue tasks not read", "session", claim.Session, "issue", claim.Number, "err", err)
		}
	}
}

func (w *prWatcher) liveSession(name string) bool {
	sess, ok := w.store.FindSession(name)
	return ok && !sess.Archived
}

func (w *prWatcher) readIssueTask(ctx context.Context, claim state.IssueClaim) error {
	ctx, cancel := context.WithTimeout(ctx, sessionPRForgeLimit)
	defer cancel()
	target, err := w.prs.issueTarget(ctx, claim.Session, contracts.EffectRead)
	if err != nil {
		return err
	}
	if target.repo.String() != claim.Repo {
		return nil
	}
	ref, err := contracts.NewIssueRef(target.repo, claim.Number)
	if err != nil {
		return err
	}
	issue, err := target.forge.Issue(ctx, ref)
	if err != nil {
		return err
	}
	tally := tasklist.Count(issue.Body)
	return w.store.SetIssueTasks(claim.Repo, claim.Number, tally.Checked, tally.Total)
}
