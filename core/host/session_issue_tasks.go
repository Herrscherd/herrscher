package host

import (
	"context"
	"errors"
	"log/slog"
	"maps"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/tasklist"
)

const (
	issueTasksEvery           = 15 * time.Minute
	maxIssueTaskReadsPerRound = 5
)

type issueTaskKey struct {
	repo    string
	number  int
	session string
}

func (w *prWatcher) readIssueTasks(ctx context.Context) {
	now := w.clock.Now()
	if now.Before(w.limit.Until()) {
		return
	}
	claims := w.store.IssueClaims()
	w.forgetIssueReads(claims)
	reads := 0
	for _, claim := range claims {
		if ctx.Err() != nil || reads == maxIssueTaskReadsPerRound {
			return
		}
		key := issueTaskKeyOf(claim)
		if last, ok := w.issueReads[key]; ok && now.Sub(last) < issueTasksEvery {
			continue
		}
		if !w.liveSession(claim.Session) {
			continue
		}
		w.issueReads[key] = now
		reads++
		if err := w.readIssueTask(ctx, claim); err != nil {
			if limited, ok := errors.AsType[*contracts.ForgeRateLimitedError](err); ok {
				w.holdIssueReads(now, limited.Reset)
				return
			}
			if ctx.Err() == nil {
				slog.Debug("session issue tasks not read", "session", claim.Session, "issue", claim.Number, "err", err)
			}
		}
	}
}

func (w *prWatcher) forgetIssueReads(claims []state.IssueClaim) {
	live := make(map[issueTaskKey]bool, len(claims))
	for _, claim := range claims {
		live[issueTaskKeyOf(claim)] = true
	}
	maps.DeleteFunc(w.issueReads, func(key issueTaskKey, _ time.Time) bool { return !live[key] })
}

func (w *prWatcher) holdIssueReads(now, reset time.Time) {
	if !reset.After(now) {
		reset = now.Add(issueTasksEvery)
	}
	w.limit.Hold(reset)
}

func issueTaskKeyOf(claim state.IssueClaim) issueTaskKey {
	return issueTaskKey{repo: claim.Repo, number: claim.Number, session: claim.Session}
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
