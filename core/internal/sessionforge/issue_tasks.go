package sessionforge

import (
	"context"
	"errors"
	"log/slog"
	"maps"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	contractsforge "github.com/Herrscherd/herrscher-contracts/forge"
	"github.com/Herrscherd/herrscher/core/internal/forge"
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

func (w *Watcher) readIssueTasks(ctx context.Context) {
	now := w.desk.needs.Clock.Now()
	if now.Before(w.limit.Until()) {
		return
	}
	claims := w.desk.needs.Store.IssueClaims()
	w.forgetIssueReads(claims)
	reads := 0
	for _, claim := range claims {
		if ctx.Err() != nil || reads == maxIssueTaskReadsPerRound {
			return
		}
		if !w.dueIssueRead(now, claim) {
			continue
		}
		w.issueReads[issueTaskKeyOf(claim)] = now
		reads++
		if !w.readIssueTaskOrHold(ctx, now, claim) {
			return
		}
	}
}

func (w *Watcher) dueIssueRead(now time.Time, claim forge.IssueClaim) bool {
	last, read := w.issueReads[issueTaskKeyOf(claim)]
	if read && now.Sub(last) < issueTasksEvery {
		return false
	}
	return w.liveSession(claim.Session)
}

func (w *Watcher) readIssueTaskOrHold(ctx context.Context, now time.Time, claim forge.IssueClaim) bool {
	err := w.readIssueTask(ctx, claim)
	if err == nil {
		return true
	}
	if limited, ok := errors.AsType[*contractsforge.RateLimitedError](err); ok {
		w.holdIssueReads(now, limited.Reset)
		return false
	}
	if ctx.Err() == nil {
		slog.Debug("session issue tasks not read", "session", claim.Session, "issue", claim.Number, "err", err)
	}
	return true
}

func (w *Watcher) forgetIssueReads(claims []forge.IssueClaim) {
	live := make(map[issueTaskKey]bool, len(claims))
	for _, claim := range claims {
		live[issueTaskKeyOf(claim)] = true
	}
	maps.DeleteFunc(w.issueReads, func(key issueTaskKey, _ time.Time) bool { return !live[key] })
}

func (w *Watcher) holdIssueReads(now, reset time.Time) {
	if !reset.After(now) {
		reset = now.Add(issueTasksEvery)
	}
	w.limit.Hold(reset)
}

func issueTaskKeyOf(claim forge.IssueClaim) issueTaskKey {
	return issueTaskKey{repo: claim.Repo, number: claim.Number, session: claim.Session}
}

func (w *Watcher) liveSession(name string) bool {
	sess, ok := w.desk.needs.Store.ForgeSession(name)
	return ok && !sess.Archived
}

func (w *Watcher) readIssueTask(ctx context.Context, claim forge.IssueClaim) error {
	ctx, cancel := w.desk.bounded(ctx)
	defer cancel()
	tracker, err := w.desk.sessionOrigin(ctx, claim.Session, contracts.EffectRead)
	if err != nil {
		return err
	}
	if tracker.repo.String() != claim.Repo {
		return nil
	}
	ref, err := contractsforge.NewIssueRef(tracker.repo, claim.Number)
	if err != nil {
		return err
	}
	issue, err := tracker.forge.Issue(ctx, ref)
	if err != nil {
		return err
	}
	tally := forge.CountTasks(issue.Body)
	return w.desk.needs.Store.SetIssueTasks(claim.Repo, claim.Number, tally.Checked, tally.Total)
}
