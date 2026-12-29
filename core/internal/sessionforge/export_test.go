package sessionforge

import (
	"context"
	"time"

	contractsforge "github.com/Herrscherd/herrscher-contracts/forge"
	"github.com/Herrscherd/herrscher/core/internal/checkout"
	"github.com/Herrscherd/herrscher/core/internal/forge"
)

const (
	HeldEndLimit    = heldEndLimit
	IssueTasksEvery = issueTasksEvery
	WatchScan       = watchScan
)

func (d *Desk) ObserveReviewers(ctx context.Context, remote contractsforge.Forge, pull contractsforge.PullRequest, names ...string) {
	d.observeReviewers(ctx, remote, pull, names...)
}

func AwaitsUser(record forge.PullRequestRecord, reviewers forge.PullRequestReviewers) bool {
	return awaitsUser(record, reviewers)
}

func (d *Desk) Record(name string, record forge.PullRequestRecord) error {
	return d.record(name, record)
}

func (d *Desk) AnnounceEnd(name string, record forge.PullRequestRecord) {
	d.announceEnd(name, record)
}

func (d *Desk) AnnounceHeldEnd(ctx context.Context, name string) error {
	return d.announceHeldEnd(ctx, name)
}

func (d *Desk) HoldEnd(name string) { d.holdEnd(name) }

func (d *Desk) ForgetHeldEnd(name string) { d.ends.forget(name) }

func (d *Desk) HeldEnds() []string { return d.ends.sorted() }

func (d *Desk) HoldRefresh(ctx context.Context, name string) (func(), error) {
	return d.refreshes.acquire(ctx, name)
}

func (d *Desk) SetLimit(limit time.Duration) { d.needs.Limit = limit }

func (d *Desk) Remember(name string, pull contractsforge.PullRequest, seen time.Time) {
	d.sightings.remember(name, pull, seen)
}

func (d *Desk) Remembers(name string, ref contractsforge.PullRequestRef) bool {
	_, ok := d.sightings.fresh(name, ref)
	return ok
}

type Following struct {
	Number int
	Done   <-chan struct{}
}

func (w *Watcher) Following(name string) (Following, bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	follow, ok := w.follows[name]
	if !ok {
		return Following{}, false
	}
	return Following{Number: follow.number, Done: follow.done}, true
}

func (w *Watcher) RefusedUntil(name string) (time.Time, bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	refusal, ok := w.refusals[name]
	if !ok {
		return time.Time{}, false
	}
	return refusal.until, true
}

func (w *Watcher) Groups() int {
	w.mu.Lock()
	defer w.mu.Unlock()
	return len(w.groups)
}

func (w *Watcher) IssueReads() int { return len(w.issueReads) }

func (w *Watcher) HeldUntil() time.Time { return w.limit.Until() }

func (w *Watcher) StartWithoutDelay() { w.stagger = func() time.Duration { return 0 } }

func (w *Watcher) DropLimit() { w.limit = nil }

func (w *Watcher) Wait() { w.watches.Wait() }

func (w *Watcher) Round(ctx context.Context) { w.round(ctx) }

func (w *Watcher) Scan(ctx context.Context) { w.scan(ctx) }

func (w *Watcher) Wanted() map[string]int { return w.wanted() }

func (w *Watcher) AnnounceHeldEnds(ctx context.Context) { w.announceHeldEnds(ctx) }

func (w *Watcher) ReadIssueTasks(ctx context.Context) { w.readIssueTasks(ctx) }

func (w *Watcher) CatchUp(ctx context.Context, name string, pull contractsforge.PullRequest, seen time.Time) {
	key := groupKey{repo: pull.Ref.Repo().String(), number: pull.Ref.Number()}
	w.catchUp(ctx, &watchGroup{key: key, last: pull, lastSeen: seen, hasLast: true}, name)
}

type Group struct {
	watcher *Watcher
	group   *watchGroup
}

func (w *Watcher) Join(client contractsforge.Forge, ref contractsforge.PullRequestRef, names ...string) Group {
	members := make(map[string]bool, len(names))
	for _, name := range names {
		members[name] = true
	}
	return Group{watcher: w, group: &watchGroup{key: groupKey{repo: ref.Repo().String(), number: ref.Number()}, forge: client, members: members}}
}

func (g Group) Save(ctx context.Context, pull contractsforge.PullRequest) error {
	return g.watcher.save(g.group)(ctx, pull)
}

func (g Group) CatchUp(ctx context.Context, name string) { g.watcher.catchUp(ctx, g.group, name) }

func (g Group) Saving() bool {
	if !g.group.saveMu.TryLock() {
		return true
	}
	g.group.saveMu.Unlock()
	return false
}

func PushedBranch(ctx context.Context, dir string, repo contractsforge.RepoRef) (string, error) {
	return gitTree(dir).pushedBranch(ctx, repo, nil)
}

func Pushed(ctx context.Context, dir, branch string) (bool, error) {
	return gitTree(dir).pushed(ctx, branch, nil)
}

func DefaultBranch(ctx context.Context, dir string) (string, error) {
	return gitTree(dir).defaultBranch(ctx)
}

func gitTree(dir string) workTree { return workTree{git: checkout.Git, dir: dir} }
