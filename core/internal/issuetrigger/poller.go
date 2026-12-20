package issuetrigger

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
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
}

// Poller opens one session per issue that a repository's filters select, at most once per issue.
type Poller struct {
	store   Store
	open    Opener
	creator Creator
	seed    func(session, task string) bool
	task    func(contracts.ForgeRepoRef, contracts.Issue) string
	now     func() time.Time
}

// NewPoller returns a Poller that reads through open and opens sessions through creator.
func NewPoller(store Store, open Opener, creator Creator, seed func(session, task string) bool,
	task func(contracts.ForgeRepoRef, contracts.Issue) string, now func() time.Time,
) *Poller {
	return &Poller{store: store, open: open, creator: creator, seed: seed, task: task, now: now}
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
	taken := takenNumbers(record)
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

// Offer claims issue for target when the trigger selects it and returns the function that opens its session.
func (p *Poller) Offer(target Target, issue contracts.Issue, texts []string) (func(context.Context) error, error) {
	if issue.IsPullRequest || !Trusted(issue.Author) || !selects(target, issue, texts) {
		return nil, ErrNotOffered
	}
	name, claimed, err := p.claim(target, issue)
	if err != nil {
		return nil, err
	}
	if !claimed {
		return nil, ErrNotOffered
	}
	return func(ctx context.Context) error { return p.openSession(ctx, target, issue, name) }, nil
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
	name, claimed, err := p.claim(target, issue)
	if err != nil || !claimed {
		return false, err
	}
	if err := p.openSession(ctx, target, issue, name); err != nil {
		return false, err
	}
	return true, nil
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
		slog.Warn("issue trigger: a session already bears this issue's name, the issue is skipped", "repo", repo, "session", name)
		return "", false, nil
	}
	return name, true, nil
}

func (p *Poller) openSession(ctx context.Context, target Target, issue contracts.Issue, name string) error {
	repo := target.Repo.String()
	number := issue.Ref.Number()
	spec := contracts.CreateSession{Name: name, Agent: target.Agent, Clone: "https://" + repo}
	if _, err := p.creator.Create(contracts.WithPrincipal(ctx, authz.LocalPrincipal), spec); err != nil {
		if releaseErr := p.store.ReleaseIssue(repo, number); releaseErr != nil {
			return errors.Join(fmt.Errorf("issue trigger %s: open #%d: %w", repo, number, err), releaseErr)
		}
		return fmt.Errorf("issue trigger %s: open #%d: %w", repo, number, err)
	}
	if !p.seed(name, p.task(target.Repo, issue)) {
		slog.Warn("issue trigger: the session opened but took no task, it is closed and the issue is released", "repo", repo, "session", name)
		return p.undoOpen(ctx, repo, number, name)
	}
	return nil
}

func (p *Poller) undoOpen(ctx context.Context, repo string, number int, name string) error {
	_, closeErr := p.creator.Close(contracts.WithPrincipal(ctx, authz.LocalPrincipal), name, true)
	releaseErr := p.store.ReleaseIssue(repo, number)
	if err := errors.Join(closeErr, releaseErr); err != nil {
		return fmt.Errorf("issue trigger %s: undo #%d: %w", repo, number, err)
	}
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

func takenNumbers(record state.IssueTriggerState) map[int]bool {
	taken := make(map[int]bool, len(record.Taken))
	for _, entry := range record.Taken {
		taken[entry.Number] = true
	}
	return taken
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
