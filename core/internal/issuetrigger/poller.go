package issuetrigger

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/forge"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

// MaxSessionsPerPoll bounds the sessions one poll opens across all the filters of a repository.
const MaxSessionsPerPoll = 3

const maxSessionName = 64

var errWatchMoved = errors.New("issue watch moved by another read")

// Opener returns the forge client that reads the issues of host.
type Opener func(ctx context.Context, target Target) (contracts.Forge, error)

// Creator opens a session from a spec, as the host does for schedules, and closes one it opened.
type Creator interface {
	Create(context.Context, contracts.CreateSession) (contracts.Result, error)
	Close(ctx context.Context, name string, force bool) (contracts.Result, error)
}

// Store is the persisted issue trigger record the poller reads and advances.
type Store interface {
	IssueTriggerRepo(repo string) state.IssueTriggerState
	SessionNamed(name string) bool
	AdvanceIssueWatch(repo, filter string, expected, next state.IssueWatch) (bool, error)
	ClaimIssue(repo string, number int, session string) (bool, error)
	ReleaseIssue(repo string, number int) error
	MarkIssueSeeded(repo string, number int) error
	FailIssueSeed(repo string, number int) (int, error)
	RetakeIssue(repo string, number int, session string) (bool, error)
	SessionIncarnation(name string) string
	BindIssueSession(repo string, number int, incarnation string) error
}

const maxSeedFailures = 3

// Notifier tells the operator that the task of issue number of repo was refused failures times and the issue is set aside.
type Notifier func(repo string, number, failures int)

// Poller opens one session per issue that a repository's filters select, and hands it the task until the task is delivered.
type Poller struct {
	store    Store
	open     Opener
	creator  Creator
	seed     func(session, task string) bool
	task     func(contracts.ForgeRepoRef, contracts.Issue) string
	now      func() time.Time
	notify   Notifier
	log      *slog.Logger
	mu       sync.Mutex
	offering map[offerKey]struct{}
}

type offerKey struct {
	repo   string
	number int
}

// SetLogger sets where the poller writes its warnings, the default logger when unset.
func (p *Poller) SetLogger(log *slog.Logger) { p.log = log }

// SetNotifier wires the operator notice given when an issue's task is refused maxSeedFailures times.
func (p *Poller) SetNotifier(notify Notifier) { p.notify = notify }

// NewPoller returns a Poller that reads through open and opens sessions through creator.
func NewPoller(store Store, open Opener, creator Creator, seed func(session, task string) bool,
	task func(contracts.ForgeRepoRef, contracts.Issue) string, now func() time.Time,
) *Poller {
	return &Poller{store: store, open: open, creator: creator, seed: seed, task: task, now: now, log: slog.Default(), offering: make(map[offerKey]struct{})}
}

// Poll reads every filter of target that still has session budget and opens the sessions their issues call for.
func (p *Poller) Poll(ctx context.Context, target Target) error {
	forgeClient, err := p.open(ctx, target)
	if err != nil {
		return fmt.Errorf("issue trigger %s: open forge: %w", target.Repo.String(), err)
	}
	remaining := MaxSessionsPerPoll
	for _, filter := range target.Filters {
		if remaining == 0 {
			break
		}
		opened, err := p.pollFilter(ctx, forgeClient, target, filter, remaining)
		if err != nil {
			return err
		}
		remaining -= opened
	}
	return nil
}

func (p *Poller) pollFilter(ctx context.Context, forgeClient contracts.Forge, target Target, filter Filter, limit int) (int, error) {
	repo := target.Repo.String()
	record := p.store.IssueTriggerRepo(repo)
	watch := record.Watches[filter.Key()]
	if watch.Since.IsZero() {
		_, err := p.store.AdvanceIssueWatch(repo, filter.Key(), state.IssueWatch{}, state.IssueWatch{Since: p.now().UTC()})
		return 0, err
	}
	reader := newListingReader(forgeClient, target.Repo, filter.query(watch.Since), watch.Revision)
	taken := p.settledNumbers(record)
	issues, truncated, err := forge.CollectUpTo(ctx, limit, func(issue contracts.Issue) bool {
		return reader.keep(issue, taken)
	}, reader.fetch)
	if err != nil {
		return 0, fmt.Errorf("issue trigger %s: read %s: %w", repo, filter.Key(), err)
	}
	if reader.notModified {
		return 0, nil
	}
	writer := &watchWriter{store: p.store, repo: repo, filter: filter.Key(), current: watch}
	opened, err := p.openIssues(ctx, target, issues, writer)
	if errors.Is(err, errWatchMoved) {
		return opened, nil
	}
	if err != nil {
		return opened, err
	}
	if err := writer.settle(reader, truncated, len(issues), watch.Since); err != nil && !errors.Is(err, errWatchMoved) {
		return opened, err
	}
	return opened, nil
}

// ErrNotOffered reports that the trigger does not offer the issue to a session.
var ErrNotOffered = errors.New("issue not offered to the trigger")

// Offer claims issue for target when the trigger selects it and returns the function that opens its session, which must be called: until it runs, the issue is skipped.
func (p *Poller) Offer(target Target, issue contracts.Issue, texts []string) (func(context.Context) error, error) {
	if issue.IsPullRequest || !Trusted(issue.Author) || !selects(target, issue, texts) {
		return nil, ErrNotOffered
	}
	key := offerKey{repo: target.Repo.String(), number: issue.Ref.Number()}
	p.mu.Lock()
	name, claimed, err := p.claim(target, issue)
	if err == nil && claimed {
		p.offering[key] = struct{}{}
	}
	p.mu.Unlock()
	if err != nil {
		return nil, err
	}
	if !claimed {
		return nil, ErrNotOffered
	}
	return func(ctx context.Context) error {
		defer p.endOffer(key)
		return p.openSession(ctx, target, issue, name, false)
	}, nil
}

func (p *Poller) endOffer(key offerKey) {
	p.mu.Lock()
	defer p.mu.Unlock()
	delete(p.offering, key)
}

func selects(target Target, issue contracts.Issue, texts []string) bool {
	return slices.ContainsFunc(target.Filters, func(filter Filter) bool { return filter.Matches(issue, texts) })
}

func (p *Poller) openIssues(ctx context.Context, target Target, issues []contracts.Issue, writer *watchWriter) (int, error) {
	opened := 0
	for index := range issues {
		issue := issues[index]
		done, err := p.openIssue(ctx, target, issue)
		if err != nil {
			return opened, err
		}
		if done {
			opened++
		}
		if err := writer.moveTo(state.IssueWatch{Since: issue.UpdatedAt}); err != nil {
			return opened, err
		}
	}
	return opened, nil
}

func (p *Poller) openIssue(ctx context.Context, target Target, issue contracts.Issue) (bool, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	repo := target.Repo.String()
	number := issue.Ref.Number()
	if _, offered := p.offering[offerKey{repo: repo, number: number}]; offered {
		return false, errWatchMoved
	}
	if entry, ok := p.takenEntry(repo, number); ok {
		return p.reopenTaken(ctx, target, issue, entry)
	}
	claimedName, claimed, err := p.claim(target, issue)
	if err != nil || !claimed {
		return false, err
	}
	if err := p.openSession(ctx, target, issue, claimedName, false); err != nil {
		return false, err
	}
	return true, nil
}

func (p *Poller) reopenTaken(ctx context.Context, target Target, issue contracts.Issue, entry state.TakenIssue) (bool, error) {
	repo := target.Repo.String()
	number := issue.Ref.Number()
	if entry.Seeded || entry.Failures >= maxSeedFailures {
		return false, nil
	}
	if p.store.SessionNamed(entry.Session) {
		if !p.sessionBoundToIssue(repo, entry) {
			return false, nil
		}
		return false, p.deliver(ctx, target, issue, entry.Session, false)
	}
	name := SessionName(target.Repo, number)
	retaken, err := p.store.RetakeIssue(repo, number, name)
	if err != nil || !retaken {
		return false, err
	}
	if err := p.openSession(ctx, target, issue, name, true); err != nil {
		return false, err
	}
	return true, nil
}

func (p *Poller) sessionBoundToIssue(repo string, entry state.TakenIssue) bool {
	if entry.Incarnation == "" {
		p.log.Warn("issue trigger: the session bearing this issue's name has no recorded identity, the issue is skipped", "repo", repo, "session", entry.Session)
		return false
	}
	if entry.Incarnation != p.store.SessionIncarnation(entry.Session) {
		p.log.Warn("issue trigger: a session of another context bears this issue's name, the issue is skipped", "repo", repo, "session", entry.Session)
		return false
	}
	return true
}

func (p *Poller) takenEntry(repo string, number int) (state.TakenIssue, bool) {
	for _, entry := range p.store.IssueTriggerRepo(repo).Taken {
		if entry.Number == number {
			return entry, true
		}
	}
	return state.TakenIssue{}, false
}

func (p *Poller) claim(target Target, issue contracts.Issue) (string, bool, error) {
	repo := target.Repo.String()
	number := issue.Ref.Number()
	name := SessionName(target.Repo, number)
	claimed, err := p.store.ClaimIssue(repo, number, name)
	if err != nil {
		return "", false, fmt.Errorf("issue trigger %s: claim #%d: %w", repo, number, err)
	}
	if !claimed {
		return "", false, nil
	}
	if p.store.SessionNamed(name) {
		p.log.Warn("issue trigger: a session already bears this issue's name, the issue is skipped", "repo", repo, "session", name)
		return "", false, nil
	}
	return name, true, nil
}

func (p *Poller) openSession(ctx context.Context, target Target, issue contracts.Issue, name string, retaken bool) error {
	repo := target.Repo.String()
	number := issue.Ref.Number()
	spec := contracts.CreateSession{Name: name, Agent: target.Agent, Clone: "https://" + repo}
	if _, err := p.creator.Create(contracts.WithPrincipal(ctx, authz.LocalPrincipal), spec); err != nil {
		if retaken {
			return fmt.Errorf("issue trigger %s: open #%d: %w", repo, number, err)
		}
		if releaseErr := p.store.ReleaseIssue(repo, number); releaseErr != nil {
			return errors.Join(fmt.Errorf("issue trigger %s: open #%d: %w", repo, number, err), releaseErr)
		}
		return fmt.Errorf("issue trigger %s: open #%d: %w", repo, number, err)
	}
	if err := p.store.BindIssueSession(repo, number, p.store.SessionIncarnation(name)); err != nil {
		return fmt.Errorf("issue trigger %s: bind #%d: %w", repo, number, err)
	}
	return p.deliver(ctx, target, issue, name, true)
}

func (p *Poller) deliver(ctx context.Context, target Target, issue contracts.Issue, name string, fresh bool) error {
	repo := target.Repo.String()
	number := issue.Ref.Number()
	if p.seed(name, p.task(target.Repo, issue)) {
		return p.store.MarkIssueSeeded(repo, number)
	}
	failures, err := p.store.FailIssueSeed(repo, number)
	if err != nil {
		return fmt.Errorf("issue trigger %s: count #%d: %w", repo, number, err)
	}
	if failures == maxSeedFailures && p.notify != nil {
		p.notify(repo, number, failures)
	}
	if !fresh {
		p.log.Warn("issue trigger: the task was refused, the session is kept and the task is tried again", "repo", repo, "session", name, "failures", failures)
		return nil
	}
	_, closeErr := p.creator.Close(contracts.WithPrincipal(ctx, authz.LocalPrincipal), name, true)
	if closeErr != nil {
		p.log.Error("issue trigger: the refused session could not be closed, it stays and the task is tried again", "repo", repo, "session", name, "err", closeErr)
		return fmt.Errorf("issue trigger %s: close #%d: %w", repo, number, closeErr)
	}
	p.log.Warn("issue trigger: the session refused its task and was closed, the issue is retaken later", "repo", repo, "session", name, "failures", failures)
	return nil
}

type watchWriter struct {
	store   Store
	repo    string
	filter  string
	current state.IssueWatch
}

func (w *watchWriter) moveTo(next state.IssueWatch) error {
	if sameWatchState(next, w.current) {
		return nil
	}
	moved, err := w.store.AdvanceIssueWatch(w.repo, w.filter, w.current, next)
	if err != nil {
		return fmt.Errorf("issue trigger %s: advance %s: %w", w.repo, w.filter, err)
	}
	if !moved {
		return errWatchMoved
	}
	w.current = next
	return nil
}

func (w *watchWriter) settle(reader *listingReader, truncated bool, handled int, readSince time.Time) error {
	if truncated {
		if handled == 0 && reader.latest.After(w.current.Since) {
			if err := w.moveTo(state.IssueWatch{Since: reader.latest}); err != nil {
				return err
			}
		}
		return w.moveTo(state.IssueWatch{Since: w.current.Since})
	}
	if reader.latest.After(w.current.Since) {
		return w.moveTo(state.IssueWatch{Since: reader.latest})
	}
	if !w.current.Since.Equal(readSince) {
		return nil
	}
	return w.moveTo(state.IssueWatch{Since: w.current.Since, Revision: reader.revisionOut})
}

func sameWatchState(a, b state.IssueWatch) bool {
	return a.Since.Equal(b.Since) && a.Revision == b.Revision
}

func (p *Poller) settledNumbers(record state.IssueTriggerState) map[int]bool {
	settled := make(map[int]bool, len(record.Taken))
	for _, entry := range record.Taken {
		switch {
		case entry.Seeded || entry.Failures >= maxSeedFailures:
			settled[entry.Number] = true
		case p.store.SessionNamed(entry.Session) && !p.sessionBoundToIssue(record.Repo, entry):
			settled[entry.Number] = true
		}
	}
	return settled
}

// SessionName returns the session name of issue number of repo: issue-<namespace>-<repo>-<number>, every byte outside [A-Za-z0-9_] replaced by a dash, the slug cut so the whole name stays within 64 bytes.
func SessionName(repo contracts.ForgeRepoRef, number int) string {
	suffix := fmt.Sprintf("-%d", number)
	slug := sanitize("issue-" + repo.Namespace() + "-" + repo.Name())
	if room := maxSessionName - len(suffix); len(slug) > room {
		slug = strings.TrimRight(slug[:room], "-")
	}
	return slug + suffix
}

func sanitize(text string) string {
	var out strings.Builder
	for _, character := range text {
		switch {
		case character >= 'a' && character <= 'z', character >= 'A' && character <= 'Z', character >= '0' && character <= '9', character == '_':
			out.WriteRune(character)
		default:
			out.WriteByte('-')
		}
	}
	return out.String()
}
