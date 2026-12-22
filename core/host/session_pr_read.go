package host

import (
	"cmp"
	"context"
	"encoding/json"
	"path/filepath"
	"slices"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const (
	verbPRInbox     = "inbox"
	verbPRFile      = "file"
	verbPRCommits   = "commits"
	defaultFileLine = 1
)

var errSessionPRFileOutside = sessionPRError{clitext.SessionPRFileOutside}

type prInboxView struct {
	Session      string `json:"session"`
	Number       int    `json:"number"`
	URL          string `json:"url"`
	Draft        bool   `json:"draft"`
	Merge        string `json:"merge"`
	Checks       string `json:"checks"`
	Author       string `json:"author"`
	LatestReview string `json:"latestReview"`
	AwaitsUser   bool   `json:"awaitsUser"`
}

type prFileView struct {
	Host     string `json:"host"`
	Session  string `json:"session"`
	Path     string `json:"path"`
	Absolute string `json:"absolute"`
	Line     int    `json:"line"`
}

func awaitsUser(record state.PullRequestRecord) bool {
	return !record.Draft && record.Merge == contracts.MergeStateClean
}

func (p sessionPRs) inbox(ctx context.Context, _ contracts.Input) (contracts.Result, error) {
	caller := principalOf(ctx).Session
	views := []prInboxView{}
	sessions := p.store.SnapshotSessions()
	for i := range sessions {
		sess := &sessions[i]
		record := sess.PullRequestRecord()
		if record.Number == 0 || record.State != contracts.PullRequestOpen {
			continue
		}
		if caller != "" && !inSubtreeOf(p.store, caller, sess.Name) {
			continue
		}
		views = append(views, inboxViewOf(sess.Name, record))
	}
	slices.SortStableFunc(views, compareInbox)
	b, err := json.Marshal(views)
	return contracts.DataResult(string(b)), err
}

func inboxViewOf(name string, record state.PullRequestRecord) prInboxView {
	return prInboxView{
		Session:      name,
		Number:       record.Number,
		URL:          record.URL,
		Draft:        record.Draft,
		Merge:        record.Merge.String(),
		Checks:       record.Checks.String(),
		Author:       record.Author,
		LatestReview: string(record.LatestReview),
		AwaitsUser:   awaitsUser(record),
	}
}

func compareInbox(left, right prInboxView) int {
	if left.AwaitsUser != right.AwaitsUser {
		if left.AwaitsUser {
			return -1
		}
		return 1
	}
	return cmp.Compare(left.Session, right.Session)
}

func (p sessionPRs) file(ctx context.Context, input contracts.Input) (contracts.Result, error) {
	name := input.Get(paramName)
	sess, err := p.session(name)
	if err != nil {
		return contracts.Result{}, err
	}
	language := namedSessionLanguage(p.store, name, p.lang())
	if refusal := p.remoteRefusal(language, name, sess); refusal != nil {
		return contracts.Result{}, refusal
	}
	dir, err := p.workDir(language, name, sess)
	if err != nil {
		return contracts.Result{}, err
	}
	line, err := p.fileLine(language, input.Get(paramLine))
	if err != nil {
		return contracts.Result{}, err
	}
	absolute, relative, err := resolveWorktreeFile(dir, input.Get(paramPath))
	if err != nil {
		return contracts.Result{}, p.messages.Failure(language, errSessionPRFileOutside, errSessionPRFileOutside.key, clitext.Params{clitext.ParamPath: escapeLine(input.Get(paramPath))})
	}
	b, err := json.Marshal(prFileView{Host: hostOfSession(sess), Session: name, Path: relative, Absolute: absolute, Line: line})
	return contracts.DataResult(string(b)), err
}

func (p sessionPRs) fileLine(language i18n.Language, raw string) (int, error) {
	if strings.TrimSpace(raw) == "" {
		return defaultFileLine, nil
	}
	line, err := diffLine(raw)
	if err != nil || line < defaultFileLine {
		return 0, p.inputFailure(language, contracts.ErrInvalidDiffLine, raw)
	}
	return line, nil
}

func resolveWorktreeFile(dir, raw string) (absolute, relative string, err error) {
	if !filepath.IsLocal(raw) {
		return "", "", errSessionPRFileOutside
	}
	root, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return "", "", err
	}
	resolved, err := filepath.EvalSymlinks(filepath.Join(root, raw))
	if err != nil {
		return "", "", err
	}
	relative, err = filepath.Rel(root, resolved)
	if err != nil || !filepath.IsLocal(relative) {
		return "", "", errSessionPRFileOutside
	}
	return resolved, filepath.ToSlash(relative), nil
}

func hostOfSession(sess state.Session) string {
	if sess.Host == "" {
		return state.LocalHost
	}
	return sess.Host
}

func (p sessionPRs) commits(ctx context.Context, input contracts.Input) (contracts.Result, error) {
	ctx, cancel := context.WithTimeout(ctx, p.forgeLimit)
	defer cancel()
	name := input.Get(paramName)
	sess, err := p.session(name)
	if err != nil {
		return contracts.Result{}, err
	}
	language := namedSessionLanguage(p.store, name, p.lang())
	if refusal := p.remoteRefusal(language, name, sess); refusal != nil {
		return contracts.Result{}, refusal
	}
	dir, err := p.workDir(language, name, sess)
	if err != nil {
		return contracts.Result{}, err
	}
	base, err := sessionGitBase(ctx, dir, sess)
	if err != nil {
		return contracts.Result{}, p.faultError(language, err, prFacts{})
	}
	commits, err := unpushedCommits(ctx, dir, base+"..HEAD")
	if err != nil {
		return contracts.Result{}, p.faultError(language, err, prFacts{})
	}
	b, err := json.Marshal(commits)
	return contracts.DataResult(string(b)), err
}
