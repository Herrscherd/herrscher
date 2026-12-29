package sessionforge

import (
	"context"
	"log/slog"
	"math/rand/v2"
	"sync"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	contractsforge "github.com/Herrscherd/herrscher-contracts/forge"
	"github.com/Herrscherd/herrscher/core/internal/ciloop"
	"github.com/Herrscherd/herrscher/core/internal/forge"
	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/internal/prwatch"
)

const (
	watchScan      = time.Minute
	watchEvery     = time.Minute
	watchFeedPause = time.Hour
	watchRetryBase = 30 * time.Second
	watchRetryCap  = 15 * time.Minute
	watchJitter    = 0.2
	watchFactor    = 2
)

// Watcher keeps what the sessions record of their pull requests and issues in step with the forge.
type Watcher struct {
	desk       *Desk
	limit      *prwatch.Limit
	policy     prwatch.Policy
	stagger    func() time.Duration
	watches    sync.WaitGroup
	mu         sync.Mutex
	follows    map[string]*sessionFollow
	groups     map[groupKey]*watchGroup
	refusals   map[string]*watchRefusal
	issueReads map[issueTaskKey]time.Time
	ci         *ciloop.Loop
}

type groupKey struct {
	repo   string
	number int
}

type sessionFollow struct {
	number int
	cancel context.CancelFunc
	done   chan struct{}
}

type watchGroup struct {
	key      groupKey
	forge    contractsforge.Forge
	saveMu   sync.Mutex
	last     contractsforge.PullRequest
	lastSeen time.Time
	hasLast  bool
	ciMu     sync.Mutex
	ciBusy   bool
	ciDirty  bool
	ciPull   contractsforge.PullRequest
	members  map[string]bool
	cancel   context.CancelFunc
	finished chan struct{}
}

type watchRefusal struct {
	number int
	until  time.Time
	retry  obs.Backoff
}

// NewWatcher returns the watcher of the pull requests that desk serves. It gives what their
// checks say to checks, and their threads to the review loop of the desk.
func NewWatcher(desk *Desk, checks *ciloop.Loop) *Watcher {
	return &Watcher{
		desk:       desk,
		ci:         checks,
		limit:      &prwatch.Limit{},
		policy:     watchPolicy(),
		stagger:    watchStagger,
		follows:    make(map[string]*sessionFollow),
		groups:     make(map[groupKey]*watchGroup),
		refusals:   make(map[string]*watchRefusal),
		issueReads: make(map[issueTaskKey]time.Time),
	}
}

func watchPolicy() prwatch.Policy {
	return prwatch.Policy{
		Every:     watchEvery,
		Backoff:   obs.Backoff{Base: watchRetryBase, Max: watchRetryCap, Factor: watchFactor, Jitter: watchJitter},
		FeedPause: watchFeedPause,
	}
}

func watchStagger() time.Duration {
	jitter := rand.Float64
	return time.Duration(jitter() * float64(watchEvery))
}

// Run follows the pull requests of the sessions until ctx ends, then waits for what it started.
func (w *Watcher) Run(ctx context.Context) {
	defer w.watches.Wait()
	ticker := time.NewTicker(watchScan)
	defer ticker.Stop()
	for {
		w.round(ctx)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (w *Watcher) round(ctx context.Context) {
	w.announceHeldEnds(ctx)
	w.scan(ctx)
	w.readIssueTasks(ctx)
}

func (w *Watcher) announceHeldEnds(ctx context.Context) {
	if !w.desk.needs.Announcer.Ready() {
		return
	}
	roundCtx, cancel := context.WithTimeout(ctx, w.desk.needs.Limit)
	defer cancel()
	names := w.desk.ends.sorted()
	for position, name := range names {
		err := w.desk.announceHeldEnd(roundCtx, name)
		if err == nil {
			w.desk.ends.forget(name)
			continue
		}
		if ctx.Err() != nil {
			return
		}
		if roundCtx.Err() != nil {
			slog.Warn("held session pull request ends deferred to the next round, the round ran out of time", "remaining", len(names)-position, "err", err)
			return
		}
		slog.Warn("held session pull request end not recorded, kept for the next round", "session", name, "err", err)
	}
}

func (w *Watcher) scan(ctx context.Context) {
	wanted := w.wanted()
	w.mu.Lock()
	defer w.mu.Unlock()
	retired := make(map[string]<-chan struct{})
	for name, follow := range w.follows {
		if number, ok := wanted[name]; !ok || number != follow.number {
			follow.cancel()
			delete(w.follows, name)
			retired[name] = follow.done
		}
	}
	for name := range w.refusals {
		if _, ok := wanted[name]; !ok {
			delete(w.refusals, name)
		}
	}
	for name, number := range wanted {
		if _, running := w.follows[name]; running || w.refusing(name, number) {
			continue
		}
		w.startLocked(ctx, name, number, retired[name])
	}
}

func (w *Watcher) wanted() map[string]int {
	wanted := make(map[string]int)
	sessions := w.desk.needs.Store.ForgeSessions()
	for index := range sessions {
		record := sessions[index].PullRequest
		if record.Number == 0 || record.Ended() {
			continue
		}
		wanted[sessions[index].Name] = record.Number
	}
	return wanted
}

func (w *Watcher) refusing(name string, number int) bool {
	refusal, ok := w.refusals[name]
	return ok && refusal.number == number && w.desk.needs.Clock.Now().Before(refusal.until)
}

func (w *Watcher) startLocked(ctx context.Context, name string, number int, previous <-chan struct{}) {
	followCtx, cancel := context.WithCancel(ctx)
	follow := &sessionFollow{number: number, cancel: cancel, done: make(chan struct{})}
	w.follows[name] = follow
	w.watches.Add(1)
	go func() {
		defer w.watches.Done()
		defer close(follow.done)
		defer w.forget(name, follow)
		w.follow(followCtx, name, number, previous)
	}()
}

func (w *Watcher) forget(name string, follow *sessionFollow) {
	follow.cancel()
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.follows[name] == follow {
		delete(w.follows, name)
	}
}

func (w *Watcher) follow(ctx context.Context, name string, number int, previous <-chan struct{}) {
	if !awaitPrevious(ctx, previous) {
		return
	}
	subject, err := w.desk.target(ctx, name, contracts.EffectRead)
	if err != nil {
		if ctx.Err() == nil {
			slog.Debug("session pull request not followed", "session", name, "err", err)
			w.refuse(name, number)
		}
		return
	}
	key := groupKey{repo: subject.ref.Repo().String(), number: number}
	group, err := w.join(ctx, key, name, subject)
	if err != nil {
		slog.Error("session pull request watch not started", "session", name, "err", err)
		w.refuse(name, number)
		return
	}
	w.catchUp(ctx, group, name)
	select {
	case <-ctx.Done():
	case <-group.finished:
	}
	w.leave(group, name)
}

func awaitPrevious(ctx context.Context, previous <-chan struct{}) bool {
	if previous == nil {
		return ctx.Err() == nil
	}
	select {
	case <-previous:
		return ctx.Err() == nil
	case <-ctx.Done():
		return false
	}
}

func (w *Watcher) refuse(name string, number int) {
	w.mu.Lock()
	defer w.mu.Unlock()
	refusal, ok := w.refusals[name]
	if !ok || refusal.number != number {
		refusal = &watchRefusal{number: number, retry: obs.Backoff{Base: watchScan, Max: watchRetryCap, Factor: watchFactor}}
		w.refusals[name] = refusal
	}
	refusal.until = w.desk.needs.Clock.Now().Add(refusal.retry.Next(0))
}

func (w *Watcher) join(ctx context.Context, key groupKey, name string, subject target) (*watchGroup, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	delete(w.refusals, name)
	group, ok := w.groups[key]
	if !ok {
		started, err := w.startGroupLocked(ctx, key, name, subject)
		if err != nil {
			return nil, err
		}
		group = started
	}
	group.members[name] = true
	return group, nil
}

func feedOf(remote contractsforge.Forge) contractsforge.PullRequestFeed {
	feed, ok := remote.(contractsforge.PullRequestFeed)
	if !ok {
		return nil
	}
	return feed
}

func (w *Watcher) startGroupLocked(ctx context.Context, key groupKey, name string, subject target) (*watchGroup, error) {
	watch, err := prwatch.NewWatch(prwatch.Watch{
		Ref:     subject.ref,
		Since:   w.recordedRevision(name),
		Stagger: w.stagger(),
		Reader:  subject.forge,
		Feed:    feedOf(subject.forge),
		Limit:   w.limit,
		Clock:   w.desk.needs.Clock,
		Policy:  w.policy,
	})
	if err != nil {
		return nil, err
	}
	groupCtx, cancel := context.WithCancel(context.WithoutCancel(ctx))
	group := &watchGroup{key: key, forge: subject.forge, members: make(map[string]bool), cancel: cancel, finished: make(chan struct{})}
	watch.Save = w.save(group)
	w.groups[key] = group
	w.watches.Add(1)
	go func() {
		defer w.watches.Done()
		defer w.finish(group)
		watch.Run(groupCtx)
	}()
	return group, nil
}

func (w *Watcher) recordedRevision(name string) contractsforge.Revision {
	sess, ok := w.desk.needs.Store.ForgeSession(name)
	if !ok {
		return ""
	}
	return sess.PullRequest.Revision
}

func (w *Watcher) finish(group *watchGroup) {
	group.cancel()
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.groups[group.key] == group {
		delete(w.groups, group.key)
	}
	close(group.finished)
}

func (w *Watcher) leave(group *watchGroup, name string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	delete(group.members, name)
	if len(group.members) == 0 && w.groups[group.key] == group {
		group.cancel()
		delete(w.groups, group.key)
	}
}

func (w *Watcher) catchUp(ctx context.Context, group *watchGroup, name string) {
	group.saveMu.Lock()
	defer group.saveMu.Unlock()
	if !group.hasLast {
		return
	}
	if err := w.saveMember(ctx, name, group.key.number, group.last, group.lastSeen); err != nil && ctx.Err() == nil {
		slog.Warn("session pull request catch-up not saved", "session", name, "err", err)
	}
}

func (w *Watcher) save(group *watchGroup) func(context.Context, contractsforge.PullRequest) error {
	return func(ctx context.Context, pull contractsforge.PullRequest) error {
		names, first := w.saveMembers(ctx, group, pull)
		w.observeReviews(ctx, group, names, pull.Ref)
		w.observeReviewers(ctx, group, names, pull)
		w.observeCI(ctx, group, pull)
		return first
	}
}

func (w *Watcher) saveMembers(ctx context.Context, group *watchGroup, pull contractsforge.PullRequest) ([]string, error) {
	group.saveMu.Lock()
	defer group.saveMu.Unlock()
	group.last, group.lastSeen, group.hasLast = pull, w.desk.needs.Clock.Now(), true
	names := w.members(group)
	var first error
	for _, name := range names {
		if err := w.saveMember(ctx, name, group.key.number, pull, group.lastSeen); err != nil && first == nil {
			first = err
		}
	}
	return names, first
}

func (w *Watcher) observeCI(ctx context.Context, group *watchGroup, pull contractsforge.PullRequest) {
	group.ciMu.Lock()
	group.ciPull = pull
	if group.ciBusy {
		group.ciDirty = true
		group.ciMu.Unlock()
		return
	}
	group.ciBusy = true
	group.ciMu.Unlock()
	w.watches.Add(1)
	go func() {
		defer w.watches.Done()
		w.observeLatest(ctx, group)
	}()
}

func (w *Watcher) observeLatest(ctx context.Context, group *watchGroup) {
	for {
		group.ciMu.Lock()
		pull := group.ciPull
		group.ciDirty = false
		group.ciMu.Unlock()
		for _, name := range w.members(group) {
			w.ci.Observe(ctx, name, group.forge, pull)
		}
		group.ciMu.Lock()
		if !group.ciDirty {
			group.ciBusy = false
			group.ciMu.Unlock()
			return
		}
		group.ciMu.Unlock()
	}
}

func (w *Watcher) observeReviews(ctx context.Context, group *watchGroup, names []string, ref contractsforge.PullRequestRef) {
	for _, name := range names {
		w.watches.Add(1)
		go func() {
			defer w.watches.Done()
			w.desk.observeReview(ctx, name, group.forge, ref)
		}()
	}
}

func (w *Watcher) members(group *watchGroup) []string {
	w.mu.Lock()
	defer w.mu.Unlock()
	names := make([]string, 0, len(group.members))
	for name := range group.members {
		names = append(names, name)
	}
	return names
}

func (w *Watcher) saveMember(ctx context.Context, name string, number int, pull contractsforge.PullRequest, seen time.Time) error {
	release, err := w.desk.refreshes.acquire(ctx, name)
	if err != nil {
		return err
	}
	defer release()
	record := forge.NewPullRequestRecord(number, pull)
	if err := w.desk.record(name, record); err != nil {
		slog.Warn("session pull request state not saved", "session", name, "err", err)
		return err
	}
	w.desk.sightings.remember(name, pull, seen)
	return nil
}

func (w *Watcher) observeReviewers(ctx context.Context, group *watchGroup, names []string, pull contractsforge.PullRequest) {
	w.watches.Add(1)
	go func() {
		defer w.watches.Done()
		w.desk.observeReviewers(ctx, group.forge, pull, names...)
	}()
}
