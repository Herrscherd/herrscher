package sessionforge

import (
	"context"
	"errors"
	"log/slog"
	"strconv"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	contractsforge "github.com/Herrscherd/herrscher-contracts/forge"
	"github.com/Herrscherd/herrscher/core/internal/forge"
)

const (
	// MaxIssues is the most issues one listing returns.
	MaxIssues = forge.MaxPages * contractsforge.MaxPageLimit

	defaultIssues    = 100
	issueStateClosed = "closed"
	issueStateOpen   = "open"
)

var (
	// ErrNoIssueWriter refuses to write an issue at a forge that only serves them.
	ErrNoIssueWriter = errors.New("forge does not write issues")
	// ErrIssueNumber refuses a text that is not the number of an issue.
	ErrIssueNumber = errors.New("not an issue number")
	// ErrIssueState refuses a text that is not the state of an issue.
	ErrIssueState = errors.New("not an issue state")
	// ErrIssueLimit refuses a number of issues that cannot be listed.
	ErrIssueLimit = errors.New("not a number of issues")
	// ErrIssueNotFound reports an issue that the repository does not have.
	ErrIssueNotFound = errors.New("issue not found")
	// ErrPullsUnsupported refuses to list pull requests at a forge that does not serve them.
	ErrPullsUnsupported = errors.New("forge does not list pull requests")
)

// IssueFilter narrows a listing of issues, in the words of the caller. Empty words keep the open
// issues, whatever their labels, up to the usual number.
type IssueFilter struct {
	State  string
	Labels string
	Limit  string
}

// IssueList is a listing of issues of Repo. Truncated tells that more than Limit match.
type IssueList struct {
	Repo       contractsforge.RepoRef
	Items      []contractsforge.Issue
	Viewer     string
	Limit      int
	Truncated  bool
	SentInFull bool
}

// NewIssue is the issue a session asks for, its labels separated by commas.
type NewIssue struct {
	Title  string
	Body   string
	Labels string
}

type origin struct {
	forge contractsforge.Forge
	repo  contractsforge.RepoRef
}

// IssueStates are the words that name the state of an issue.
func IssueStates() []string {
	return []string{issueStateOpen, issueStateClosed}
}

// IssueState is the word that names the state of issue.
func IssueState(issue contractsforge.Issue) string {
	if issue.State == contractsforge.IssueOpen {
		return issueStateOpen
	}
	return issueStateClosed
}

// Issues lists the issues of the repository of the session name.
func (d *Desk) Issues(ctx context.Context, name string, filter IssueFilter) (IssueList, error) {
	ctx, cancel := d.bounded(ctx)
	defer cancel()
	tracker, err := d.sessionOrigin(ctx, name, contracts.EffectRead)
	if err != nil {
		return IssueList{}, err
	}
	return tracker.issues(ctx, filter)
}

func (o origin) issues(ctx context.Context, filter IssueFilter) (IssueList, error) {
	query, err := filter.query()
	if err != nil {
		return IssueList{}, err
	}
	limit, err := filter.limit()
	if err != nil {
		return IssueList{}, err
	}
	issues, truncated, err := forge.CollectUpTo(ctx, limit, isIssueOnly, func(ctx context.Context, page contractsforge.PageRequest) (contractsforge.Page[contractsforge.Issue], error) {
		return o.forge.Issues(ctx, o.repo, query, page)
	})
	if err != nil {
		return IssueList{}, err
	}
	return IssueList{Repo: o.repo, Items: issues, Limit: limit, Truncated: truncated}, nil
}

// Issue reads one issue of the repository of the session name.
func (d *Desk) Issue(ctx context.Context, name, number string) (contractsforge.Issue, error) {
	ctx, cancel := d.bounded(ctx)
	defer cancel()
	tracker, err := d.sessionOrigin(ctx, name, contracts.EffectRead)
	if err != nil {
		return contractsforge.Issue{}, err
	}
	ref, err := tracker.issueRef(number)
	if err != nil {
		return contractsforge.Issue{}, err
	}
	issue, err := tracker.forge.Issue(ctx, ref)
	if errors.Is(err, contractsforge.ErrNotFound) {
		return contractsforge.Issue{}, refuseAfter(err, ErrIssueNotFound, Facts{Number: ref.Number(), Repo: tracker.repo.String()})
	}
	return issue, err
}

// OpenIssue opens an issue in the repository of the session name. It also tells whether the issue
// is now linked to that session.
func (d *Desk) OpenIssue(ctx context.Context, name string, asked NewIssue) (contractsforge.Issue, bool, error) {
	ctx, cancel := d.bounded(ctx)
	defer cancel()
	tracker, err := d.sessionOrigin(ctx, name, contracts.EffectSend)
	if err != nil {
		return contractsforge.Issue{}, false, err
	}
	writer, err := tracker.writer()
	if err != nil {
		return contractsforge.Issue{}, false, err
	}
	opened, err := writer.OpenIssue(ctx, contractsforge.IssueDraft{Repo: tracker.repo, Title: asked.Title, Body: asked.Body, Labels: splitLabels(asked.Labels)})
	if err != nil {
		return contractsforge.Issue{}, false, err
	}
	return opened, d.linkIssue(name, tracker.repo, opened.Ref.Number()), nil
}

func (d *Desk) linkIssue(name string, repo contractsforge.RepoRef, number int) bool {
	claimed, err := d.needs.Store.ClaimIssue(repo.String(), number, name)
	if err == nil && claimed {
		return true
	}
	slog.Warn("session issue opened but not linked", "session", name, "issue", number, "err", err)
	return false
}

// CommentIssue comments an issue of the repository of the session name, and returns its number.
func (d *Desk) CommentIssue(ctx context.Context, name, number, body string) (int, error) {
	ctx, cancel := d.bounded(ctx)
	defer cancel()
	tracker, err := d.sessionOrigin(ctx, name, contracts.EffectSend)
	if err != nil {
		return 0, err
	}
	ref, err := tracker.issueRef(number)
	if err != nil {
		return 0, err
	}
	writer, err := tracker.writer()
	if err != nil {
		return 0, err
	}
	return ref.Number(), writer.CommentOnIssue(ctx, ref, body)
}

func (d *Desk) sessionOrigin(ctx context.Context, name string, effect contracts.Effect) (origin, error) {
	sess, err := d.localSession(name)
	if err != nil {
		return origin{}, err
	}
	tree, err := d.workTree(sess)
	if err != nil {
		return origin{}, err
	}
	return d.origin(ctx, tree, effect)
}

func (d *Desk) origin(ctx context.Context, tree workTree, effect contracts.Effect) (origin, error) {
	repo, err := tree.origin(ctx)
	if err != nil {
		return origin{}, err
	}
	credentials, err := d.needs.Credentials(ctx, repo, effect)
	if err != nil {
		return origin{}, err
	}
	client, err := d.needs.Open(ctx, repo.Host(), credentials)
	return origin{forge: client, repo: repo}, err
}

func (o origin) issueRef(raw string) (contractsforge.IssueRef, error) {
	number, err := strconv.Atoi(strings.TrimPrefix(strings.TrimSpace(raw), "#"))
	if err != nil || number <= 0 {
		return contractsforge.IssueRef{}, refuse(ErrIssueNumber, Facts{Value: raw})
	}
	return contractsforge.NewIssueRef(o.repo, number)
}

func (o origin) writer() (contractsforge.IssueWriter, error) {
	writer, ok := o.forge.(contractsforge.IssueWriter)
	if !ok {
		return nil, ErrNoIssueWriter
	}
	return writer, nil
}

func (f IssueFilter) query() (contractsforge.IssueQuery, error) {
	query := contractsforge.IssueQuery{Labels: splitLabels(f.Labels)}
	switch strings.ToLower(strings.TrimSpace(f.State)) {
	case "", issueStateOpen:
		query.State = contractsforge.IssueOpen
	case issueStateClosed:
		query.State = contractsforge.IssueClosed
	default:
		return contractsforge.IssueQuery{}, refuse(ErrIssueState, Facts{Value: f.State})
	}
	return query, nil
}

func (f IssueFilter) limit() (int, error) {
	raw := strings.TrimSpace(f.Limit)
	if raw == "" {
		return defaultIssues, nil
	}
	limit, err := strconv.Atoi(raw)
	if err != nil || limit <= 0 || limit > MaxIssues {
		return 0, ErrIssueLimit
	}
	return limit, nil
}

func splitLabels(raw string) []string {
	var labels []string
	for label := range strings.SplitSeq(raw, ",") {
		if trimmed := strings.TrimSpace(label); trimmed != "" {
			labels = append(labels, trimmed)
		}
	}
	return labels
}

func isIssueOnly(issue contractsforge.Issue) bool {
	return !issue.IsPullRequest
}
