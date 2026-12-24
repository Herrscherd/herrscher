package host

import (
	"context"
	"log/slog"
	"math/rand/v2"
	"sync"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/ciloop"
	"github.com/Herrscherd/herrscher/core/internal/forge"
	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/internal/prwatch"
	"github.com/Herrscherd/herrscher/core/internal/reviewloop"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const (
	prWatchScan      = time.Minute
	prWatchEvery     = time.Minute
	prWatchFeedPause = time.Hour
	prWatchRetryBase = 30 * time.Second
	prWatchRetryCap  = 15 * time.Minute
	prWatchJitter    = 0.2
	prWatchFactor    = 2
)

type prWatcher struct {
	prs        sessionPRs
	store      *state.State
	reviews    *reviewloop.Loop
	clock      prwatch.Clock
	limit      *prwatch.Limit
	policy     prwatch.Policy
	stagger    func() time.Duration
	watches    sync.WaitGroup
	mu         sync.Mutex
	follows    map[string]*sessionFollow
	groups     map[prGroupKey]*prGroup
	refusals   map[string]*prRefusal
	issueReads map[issueTaskKey]time.Time
	ci         *ciloop.Loop
}

type prGroupKey struct {
	repo   string
	number int
}

type sessionFollow struct {
	number int
	cancel context.CancelFunc
	done   chan struct{}
}

type prGroup struct {
	key      prGroupKey
	forge    contracts.Forge
	saveMu   sync.Mutex
	last     contracts.PullRequest
	lastSeen time.Time
	hasLast  bool
	ciMu     sync.Mutex
	ciBusy   bool
	ciDirty  bool
	ciPull   contracts.PullRequest
	members  map[string]bool
	cancel   context.CancelFunc
	finished chan struct{}
}

type prRefusal struct {
	number int
	until  time.Time
	retry  obs.Backoff
}

func newSessionPRWatcher(messages *clitext.Messages, lang languageSource, store *state.State, gate repositoryGate, opener sessionOpener, notices *sessionNotices, reviews *reviewloop.Loop, seed func(session, task string) bool, notify func(session string, notice contracts.Notice) bool, sightings *prSightings) *prWatcher {
	prs := newSessionPRs(messages, lang, store, gate, opener, sessionPRForgeLimit, notices, sightings)
	prs.reviews = reviews
	return &prWatcher{
		prs:        prs,
		ci:         newCILoop(messages, lang, store, notices, seed, notify),
		store:      store,
		reviews:    reviews,
		clock:      sightings.clock,
		limit:      &prwatch.Limit{},
		policy:     prWatchPolicy(),
		stagger:    prWatchStagger,
		follows:    make(map[string]*sessionFollow),
		groups:     make(map[prGroupKey]*prGroup),
		refusals:   make(map[string]*prRefusal),
		issueReads: make(map[issueTaskKey]time.Time),
	}
}

func prWatchPolicy() prwatch.Policy {
	return prwatch.Policy{
		Every:     prWatchEvery,
		Backoff:   obs.Backoff{Base: prWatchRetryBase, Max: prWatchRetryCap, Factor: prWatchFactor, Jitter: prWatchJitter},
		FeedPause: prWatchFeedPause,
	}
}

func prWatchStagger() time.Duration {
	jitter := rand.Float64
	return time.Duration(jitter() * float64(prWatchEvery))
}

func (w *prWatcher) Run(ctx context.Context) {
	defer w.watches.Wait()
	ctx = WithLocalOperator(ctx)
	ticker := time.NewTicker(prWatchScan)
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

func (w *prWatcher) round(ctx context.Context) {
	w.announceHeldEnds(ctx)
	w.scan(ctx)
	w.readIssueTasks(ctx)
}

func (w *prWatcher) announceHeldEnds(ctx context.Context) {
	if !w.prs.notices.bound() {
		return
	}
	roundCtx, cancel := context.WithTimeout(ctx, w.prs.forgeLimit)
	defer cancel()
	names := w.prs.notices.heldEndNames()
	for position, name := range names {
		err := w.prs.announceHeldEnd(roundCtx, name)
		if err == nil {
			w.prs.notices.forgetHeldEnd(name)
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

func (w *prWatcher) scan(ctx context.Context) {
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

func (w *prWatcher) wanted() map[string]int {
	wanted := make(map[string]int)
	sessions := w.store.SnapshotSessions()
	for index := range sessions {
		sess := &sessions[index]
		if sess.PullRequest == 0 || prwatch.Ended(sess.PullRequestState) {
			continue
		}
		wanted[sess.Name] = sess.PullRequest
	}
	return wanted
}

func (w *prWatcher) refusing(name string, number int) bool {
	refusal, ok := w.refusals[name]
	return ok && refusal.number == number && w.clock.Now().Before(refusal.until)
}

func (w *prWatcher) startLocked(ctx context.Context, name string, number int, previous <-chan struct{}) {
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

func (w *prWatcher) forget(name string, follow *sessionFollow) {
	follow.cancel()
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.follows[name] == follow {
		delete(w.follows, name)
	}
}

func (w *prWatcher) follow(ctx context.Context, name string, number int, previous <-chan struct{}) {
	if !awaitPrevious(ctx, previous) {
		return
	}
	target, err := w.prs.target(ctx, name, contracts.EffectRead)
	if err != nil {
		if ctx.Err() == nil {
			slog.Debug("session pull request not followed", "session", name, "err", err)
			w.refuse(name, number)
		}
		return
	}
	key := prGroupKey{repo: target.ref.Repo().String(), number: number}
	group, err := w.join(ctx, key, name, target)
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

func (w *prWatcher) refuse(name string, number int) {
	w.mu.Lock()
	defer w.mu.Unlock()
	refusal, ok := w.refusals[name]
	if !ok || refusal.number != number {
		refusal = &prRefusal{number: number, retry: obs.Backoff{Base: prWatchScan, Max: prWatchRetryCap, Factor: prWatchFactor}}
		w.refusals[name] = refusal
	}
	refusal.until = w.clock.Now().Add(refusal.retry.Next(0))
}

func (w *prWatcher) join(ctx context.Context, key prGroupKey, name string, target prTarget) (*prGroup, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	delete(w.refusals, name)
	group, ok := w.groups[key]
	if !ok {
		started, err := w.startGroupLocked(ctx, key, name, target)
		if err != nil {
			return nil, err
		}
		group = started
	}
	group.members[name] = true
	return group, nil
}

func feedOf(remote contracts.Forge) contracts.PullRequestFeed {
	feed, ok := remote.(contracts.PullRequestFeed)
	if !ok {
		return nil
	}
	return feed
}

func (w *prWatcher) startGroupLocked(ctx context.Context, key prGroupKey, name string, target prTarget) (*prGroup, error) {
	watch, err := prwatch.NewWatch(prwatch.Watch{
		Ref:     target.ref,
		Since:   w.recordedRevision(name),
		Stagger: w.stagger(),
		Reader:  target.forge,
		Feed:    feedOf(target.forge),
		Limit:   w.limit,
		Clock:   w.clock,
		Policy:  w.policy,
	})
	if err != nil {
		return nil, err
	}
	groupCtx, cancel := context.WithCancel(context.WithoutCancel(ctx))
	group := &prGroup{key: key, forge: target.forge, members: make(map[string]bool), cancel: cancel, finished: make(chan struct{})}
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

func (w *prWatcher) recordedRevision(name string) contracts.Revision {
	sess, ok := w.store.FindSession(name)
	if !ok {
		return ""
	}
	return sess.PullRequestRevision
}

func (w *prWatcher) finish(group *prGroup) {
	group.cancel()
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.groups[group.key] == group {
		delete(w.groups, group.key)
	}
	close(group.finished)
}

func (w *prWatcher) leave(group *prGroup, name string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	delete(group.members, name)
	if len(group.members) == 0 && w.groups[group.key] == group {
		group.cancel()
		delete(w.groups, group.key)
	}
}

func (w *prWatcher) catchUp(ctx context.Context, group *prGroup, name string) {
	group.saveMu.Lock()
	defer group.saveMu.Unlock()
	if !group.hasLast {
		return
	}
	if err := w.saveMember(ctx, name, group.key.number, group.last, group.lastSeen); err != nil && ctx.Err() == nil {
		slog.Warn("session pull request catch-up not saved", "session", name, "err", err)
	}
}

func (w *prWatcher) save(group *prGroup) func(context.Context, contracts.PullRequest) error {
	return func(ctx context.Context, pull contracts.PullRequest) error {
		names, first := w.saveMembers(ctx, group, pull)
		w.observeReviews(ctx, group, names, pull.Ref)
		w.observeReviewers(ctx, group, names, pull)
		w.observeCI(ctx, group, pull)
		return first
	}
}

func (w *prWatcher) saveMembers(ctx context.Context, group *prGroup, pull contracts.PullRequest) ([]string, error) {
	group.saveMu.Lock()
	defer group.saveMu.Unlock()
	group.last, group.lastSeen, group.hasLast = pull, w.clock.Now(), true
	names := w.members(group)
	var first error
	for _, name := range names {
		if err := w.saveMember(ctx, name, group.key.number, pull, group.lastSeen); err != nil && first == nil {
			first = err
		}
	}
	return names, first
}

func (w *prWatcher) observeCI(ctx context.Context, group *prGroup, pull contracts.PullRequest) {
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

func (w *prWatcher) observeLatest(ctx context.Context, group *prGroup) {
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

func (w *prWatcher) observeReviews(ctx context.Context, group *prGroup, names []string, ref contracts.PullRequestRef) {
	for _, name := range names {
		w.watches.Add(1)
		go func() {
			defer w.watches.Done()
			w.reviews.Observe(ctx, name, group.forge, ref)
		}()
	}
}

func (w *prWatcher) members(group *prGroup) []string {
	w.mu.Lock()
	defer w.mu.Unlock()
	names := make([]string, 0, len(group.members))
	for name := range group.members {
		names = append(names, name)
	}
	return names
}

func (w *prWatcher) saveMember(ctx context.Context, name string, number int, pull contracts.PullRequest, seen time.Time) error {
	release, err := w.prs.refreshes.acquire(ctx, name)
	if err != nil {
		return err
	}
	defer release()
	record := forge.NewPullRequestRecord(number, pull)
	if err := w.prs.recordPullRequest(name, record); err != nil {
		slog.Warn("session pull request state not saved", "session", name, "err", err)
		return err
	}
	w.prs.sightings.remember(name, pull, seen)
	return nil
}
