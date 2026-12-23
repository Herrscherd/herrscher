package host

import (
	"bufio"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const (
	verbPRInbox     = "inbox"
	verbPRFile      = "file"
	defaultFileLine = 1
)

var (
	errSessionPRFileOutside    = sessionPRError{clitext.SessionPRFileOutside}
	errSessionPRFileMissing    = sessionPRError{clitext.SessionPRFileMissing}
	errSessionPRFileDirectory  = sessionPRError{clitext.SessionPRFileDirectory}
	errSessionPRFileNotRegular = sessionPRError{clitext.SessionPRFileNotRegular}
	errSessionPRFileLine       = sessionPRError{clitext.SessionPRFileLinePastEnd}
)

type prInboxView struct {
	Host         string        `json:"host"`
	Session      string        `json:"session"`
	Number       int           `json:"number"`
	URL          string        `json:"url"`
	Draft        bool          `json:"draft"`
	Merge        string        `json:"merge"`
	Checks       string        `json:"checks"`
	Author       string        `json:"author"`
	LatestReview string        `json:"latestReview"`
	AwaitsUser   bool          `json:"awaitsUser"`
	Review       *prReviewView `json:"review,omitempty"`
}

type prFileView struct {
	Host    string `json:"host"`
	Session string `json:"session"`
	Path    string `json:"path"`
	Line    int    `json:"line"`
}

func awaitsUser(record state.PullRequestRecord, reviewers state.PullRequestReviewers) bool {
	if reviewHoldsUser(record) {
		return false
	}
	return !record.Draft && record.Merge == contracts.MergeStateClean && (record.Checks == contracts.ChecksPassed || record.Checks == contracts.ChecksNone) && reviewers.CurrentFor(record.Revision) && !reviewers.ChangesRequested() && !reviewers.StaleApprovalOnly()
}

func (p sessionPRs) inbox(ctx context.Context, _ contracts.Input) (contracts.Result, error) {
	views := []prInboxView{}
	sessions := p.store.SnapshotSessions()
	for i := range sessions {
		sess := &sessions[i]
		record := p.recordOf(*sess)
		if record.Number == 0 || record.State != contracts.PullRequestOpen {
			continue
		}
		if !listedForCaller(ctx, p.store, authz.ListPRInboxVerb, sess.Name) {
			continue
		}
		views = append(views, inboxViewOf(*sess, record))
	}
	slices.SortStableFunc(views, compareInbox)
	b, err := json.Marshal(views)
	return contracts.DataResult(string(b)), err
}

func inboxViewOf(sess state.Session, record state.PullRequestRecord) prInboxView {
	return prInboxView{
		Host:         hostOfSession(sess),
		Session:      sess.Name,
		Number:       record.Number,
		URL:          record.URL,
		Draft:        record.Draft,
		Merge:        record.Merge.String(),
		Checks:       record.Checks.String(),
		Author:       record.Author,
		LatestReview: string(record.LatestReview),
		AwaitsUser:   awaitsUser(record, sess.PullRequestReviewers),
		Review:       reviewViewOf(record.Review, record.HeadSHA),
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
	raw := input.Get(paramPath)
	absolute, relative, err := resolveWorktreeFile(dir, raw)
	if err != nil {
		return contracts.Result{}, p.fileFailure(language, raw, err)
	}
	if lineErr := p.checkFileLine(ctx, language, raw, absolute, line, nil); lineErr != nil {
		return contracts.Result{}, lineErr
	}
	b, err := json.Marshal(prFileView{Host: hostOfSession(sess), Session: name, Path: relative, Line: line})
	return contracts.DataResult(string(b)), err
}

func (p sessionPRs) fileFailure(language i18n.Language, raw string, err error) error {
	path := clitext.Params{clitext.ParamPath: escapeLine(raw)}
	switch {
	case errors.Is(err, errSessionPRFileOutside):
		return p.messages.Failure(language, errSessionPRFileOutside, errSessionPRFileOutside.key, path)
	case errors.Is(err, fs.ErrNotExist):
		return p.messages.Failure(language, errSessionPRFileMissing, errSessionPRFileMissing.key, path)
	default:
		return p.faultError(language, err, prFacts{})
	}
}

func (p sessionPRs) checkFileLine(ctx context.Context, language i18n.Language, raw, absolute string, line int, beforeOpen func()) error {
	file, err := openWorktreeFile(absolute, beforeOpen)
	if err != nil {
		return p.fileFailure(language, raw, err)
	}
	defer func() { logCleanup(file.Close()) }()
	info, err := file.Stat()
	if err != nil {
		return p.faultError(language, err, prFacts{})
	}
	path := clitext.Params{clitext.ParamPath: escapeLine(raw)}
	if info.IsDir() {
		return p.messages.Failure(language, errSessionPRFileDirectory, errSessionPRFileDirectory.key, path)
	}
	if !info.Mode().IsRegular() {
		return p.messages.Failure(language, errSessionPRFileNotRegular, errSessionPRFileNotRegular.key, path)
	}
	if line == defaultFileLine {
		return nil
	}
	exists, err := lineExists(ctx, file, line)
	if err != nil {
		return p.faultError(language, err, prFacts{})
	}
	if !exists {
		path[clitext.ParamLine] = line
		return p.messages.Failure(language, errSessionPRFileLine, errSessionPRFileLine.key, path)
	}
	return nil
}

func openWorktreeFile(absolute string, beforeOpen func()) (*os.File, error) {
	root, err := os.OpenRoot(filepath.Dir(absolute))
	if err != nil {
		return nil, err
	}
	defer func() { logCleanup(root.Close()) }()
	if beforeOpen != nil {
		beforeOpen()
	}
	return openNonBlocking(root, filepath.Base(absolute))
}

func lineExists(ctx context.Context, content io.Reader, line int) (bool, error) {
	reader := bufio.NewReader(content)
	for range line - 1 {
		ended, skipErr := skipLine(ctx, reader)
		if skipErr != nil || !ended {
			return false, skipErr
		}
	}
	_, err := reader.Peek(1)
	if errors.Is(err, io.EOF) {
		return false, nil
	}
	return err == nil, err
}

func skipLine(ctx context.Context, reader *bufio.Reader) (bool, error) {
	for {
		if err := ctx.Err(); err != nil {
			return false, err
		}
		_, err := reader.ReadSlice('\n')
		switch {
		case err == nil:
			return true, nil
		case errors.Is(err, bufio.ErrBufferFull):
			continue
		case errors.Is(err, io.EOF):
			return false, nil
		default:
			return false, err
		}
	}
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

func resolveWorktreeFile(dir, raw string) (string, string, error) {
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
	relative, err := filepath.Rel(root, resolved)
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
