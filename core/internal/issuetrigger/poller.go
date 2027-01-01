package issuetrigger

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	contractsforge "github.com/Herrscherd/herrscher-contracts/forge"
	"github.com/Herrscherd/herrscher-contracts/gateway"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/forge"
)

const maxSessionsPerRead = 3

const maxSessionName = 64

var errWatchMoved = errors.New("issue watch moved by another read")

// Opener returns the forge client that reads the issues of host.
type Opener func(ctx context.Context, target Target) (contractsforge.Forge, error)

// Creator opens a session from a spec, as the host does for schedules, and closes one it opened.
type Creator interface {
	Create(context.Context, gateway.CreateSession) (contracts.Result, error)
	Close(ctx context.Context, name string, force bool) (contracts.Result, error)
}

// Store is the persisted issue trigger record the poller reads and advances.
type Store interface {
	IssueTriggerRepo(repo string) Record
	IssueClaims() []forge.IssueClaim
	SessionNamed(name string) bool
	AdvanceIssueWatch(repo, filter string, expected, next Watch) (bool, error)
	ClaimIssue(repo string, number int, session string) (bool, error)
	ReleaseIssue(repo string, number int) error
	MarkIssueSeeded(repo string, number int) error
	FailIssueSeed(repo string, number int) (int, error)
	RetakeIssue(repo string, number int, session string) (bool, error)
	SessionIncarnation(name string) string
	BindIssueSession(repo string, number int, incarnation string) error
}

const maxSeedFailures = 3

// Needs is what the trigger takes from the host.
type Needs struct {
	Store    Store
	Open     Opener
	Sessions Creator
	Seed     func(session, task string) bool
	Messages *clitext.Messages
	Language func() i18n.Language
	Now      func() time.Time
	Announce func(contracts.Notice)
	Log      *slog.Logger
	Targets  []Target
}

// Poller opens one session per issue that a repository's filters select, and hands it the task until the task is delivered.
type Poller struct {
	store    Store
	open     Opener
	sessions Creator
	seed     func(session, task string) bool
	messages *clitext.Messages
	language func() i18n.Language
	now      func() time.Time
	announce func(contracts.Notice)
	log      *slog.Logger
	targets  []Target
	cadence  *cadence
	reads    sync.WaitGroup
	mu       sync.Mutex
	offering map[offerKey]struct{}
}

type offerKey struct {
	repo   string
	number int
}

// NewPoller returns the trigger of the targets in needs.
func NewPoller(needs Needs) *Poller {
	return &Poller{
		store:    needs.Store,
		open:     needs.Open,
		sessions: needs.Sessions,
		seed:     needs.Seed,
		messages: needs.Messages,
		language: needs.Language,
		now:      needs.Now,
		announce: needs.Announce,
		log:      needs.Log,
		targets:  needs.Targets,
		cadence:  newCadence(),
		offering: make(map[offerKey]struct{}),
	}
}

func (p *Poller) read(ctx context.Context, target Target) error {
	forgeClient, err := p.open(ctx, target)
	if err != nil {
		return fmt.Errorf("issue trigger %s: open forge: %w", target.Repo.String(), err)
	}
	remaining := maxSessionsPerRead
	for _, filter := range target.Filters {
		if remaining == 0 {
			break
		}
		opened, err := p.readFilter(ctx, forgeClient, target, filter, remaining)
		if err != nil {
			return err
		}
		remaining -= opened
	}
	return nil
}

func (p *Poller) readFilter(ctx context.Context, forgeClient contractsforge.Forge, target Target, filter Filter, limit int) (int, error) {
	repo := target.Repo.String()
	record := p.store.IssueTriggerRepo(repo)
	watch := record.Watches[filter.Key()]
	if watch.Since.IsZero() {
		_, err := p.store.AdvanceIssueWatch(repo, filter.Key(), Watch{}, Watch{Since: p.now().UTC()})
		return 0, err
	}
	reader := newListingReader(forgeClient, target.Repo, filter.query(watch.Since), watch.Revision)
	taken := p.settledNumbers(record)
	issues, truncated, err := forge.CollectUpTo(ctx, limit, func(issue contractsforge.Issue) bool {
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

// Serves reports whether the config declares a trigger for repo.
func (p *Poller) Serves(repo contractsforge.RepoRef) bool {
	_, served := p.targetOf(repo)
	return served
}

func (p *Poller) targetOf(repo contractsforge.RepoRef) (Target, bool) {
	for _, target := range p.targets {
		if target.Repo.SameRepo(repo) {
			return target, true
		}
	}
	return Target{}, false
}

// Offer claims issue of repo when the trigger selects it and returns the function that opens its session, which must be called: until it runs, the issue is skipped.
func (p *Poller) Offer(repo contractsforge.RepoRef, issue contractsforge.Issue, texts []string) (func(context.Context) error, error) {
	target, served := p.targetOf(repo)
	if !served || issue.IsPullRequest || !Trusted(issue.Author) || !target.selects(issue, texts) {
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

func (p *Poller) openIssues(ctx context.Context, target Target, issues []contractsforge.Issue, writer *watchWriter) (int, error) {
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
		if err := writer.moveTo(Watch{Since: issue.UpdatedAt}); err != nil {
			return opened, err
		}
	}
	return opened, nil
}

func (p *Poller) openIssue(ctx context.Context, target Target, issue contractsforge.Issue) (bool, error) {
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

func (p *Poller) reopenTaken(ctx context.Context, target Target, issue contractsforge.Issue, entry Taken) (bool, error) {
	repo := target.Repo.String()
	number := issue.Ref.Number()
	if entry.settled() {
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

func (p *Poller) sessionBoundToIssue(repo string, entry Taken) bool {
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

func (p *Poller) takenEntry(repo string, number int) (Taken, bool) {
	for _, entry := range p.store.IssueTriggerRepo(repo).Taken {
		if entry.Number == number {
			return entry, true
		}
	}
	return Taken{}, false
}

func (p *Poller) claim(target Target, issue contractsforge.Issue) (string, bool, error) {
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

func (p *Poller) openSession(ctx context.Context, target Target, issue contractsforge.Issue, name string, retaken bool) error {
	repo := target.Repo.String()
	number := issue.Ref.Number()
	spec := gateway.CreateSession{Name: name, Agent: target.Agent, Clone: "https://" + repo}
	if _, err := p.sessions.Create(contracts.WithPrincipal(ctx, authz.LocalPrincipal), spec); err != nil {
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

func (p *Poller) deliver(ctx context.Context, target Target, issue contractsforge.Issue, name string, fresh bool) error {
	repo := target.Repo.String()
	number := issue.Ref.Number()
	if p.seed(name, p.task(issue)) {
		return p.store.MarkIssueSeeded(repo, number)
	}
	failures, err := p.store.FailIssueSeed(repo, number)
	if err != nil {
		return fmt.Errorf("issue trigger %s: count #%d: %w", repo, number, err)
	}
	if failures == maxSeedFailures {
		p.announce(undeliveredNotice(repo, number, failures))
	}
	if !fresh {
		p.log.Warn("issue trigger: the task was refused, the session is kept and the task is tried again", "repo", repo, "session", name, "failures", failures)
		return nil
	}
	_, closeErr := p.sessions.Close(contracts.WithPrincipal(ctx, authz.LocalPrincipal), name, true)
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
	current Watch
}

func (w *watchWriter) moveTo(next Watch) error {
	if next.SameAs(w.current) {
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
			if err := w.moveTo(Watch{Since: reader.latest}); err != nil {
				return err
			}
		}
		return w.moveTo(Watch{Since: w.current.Since})
	}
	if reader.latest.After(w.current.Since) {
		return w.moveTo(Watch{Since: reader.latest})
	}
	if !w.current.Since.Equal(readSince) {
		return nil
	}
	return w.moveTo(Watch{Since: w.current.Since, Revision: reader.revisionOut})
}

func (p *Poller) settledNumbers(record Record) map[int]bool {
	settled := make(map[int]bool, len(record.Taken))
	for _, entry := range record.Taken {
		switch {
		case entry.settled():
			settled[entry.Number] = true
		case p.store.SessionNamed(entry.Session) && !p.sessionBoundToIssue(record.Repo, entry):
			settled[entry.Number] = true
		}
	}
	return settled
}

// SessionName returns the session name of issue number of repo: issue-<namespace>-<repo>-<number>, every byte outside [A-Za-z0-9_] replaced by a dash, the slug cut so the whole name stays within 64 bytes.
func SessionName(repo contractsforge.RepoRef, number int) string {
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
