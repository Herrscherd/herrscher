package host

import (
	"context"
	"encoding/json"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/gitref"
	"github.com/Herrscherd/herrscher/core/internal/sessiondiff"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const (
	baseSourceRecorded = "recorded"
	baseSourceInferred = "inferred"
	paramSummary       = "summary"
)

var (
	errSessionChangesRemote = sessionRefusalError{clitext.SessionChangesRemote}
	errSessionChangesNoDir  = sessionRefusalError{clitext.SessionChangesNoDir}
)

func sessionChangesVerb(name func(string) contracts.Name, messages *clitext.Messages, lang languageSource, store *state.State) contracts.LeafNode {
	return contracts.Leaf(name("changes"), contracts.EffectRead, func(ctx context.Context, input contracts.Input) (contracts.Result, error) {
		name := input.Get(paramName)
		sess, ok := store.FindSession(name)
		if !ok {
			return contracts.Result{}, &NotFoundError{Kind: kindSession, Name: name}
		}
		language := clitext.CallerLanguage(ctx, lang)
		params := clitext.Printable(clitext.Params{clitext.ParamName: name})
		dir, err := localChangesDir(messages, language, sess, params, errSessionChangesRemote, errSessionChangesNoDir)
		if err != nil {
			return contracts.Result{}, err
		}
		extras := sessionReviewExtrasOf(ctx, dir, sess, store)
		if input.Bool(paramSummary) {
			summary, summaryErr := sessiondiff.Summarize(ctx, dir, sess.Base)
			if summaryErr != nil {
				return contracts.Result{}, localizeFailure(messages, language, params, summaryErr, sessionChangesFailures())
			}
			return marshalChanges(sessionChangesSummaryView{Session: name, BaseSource: baseSource(sess), Summary: summary, sessionReviewExtras: extras})
		}
		changes, err := sessiondiff.Diff(ctx, dir, sess.Base, sessiondiff.DefaultLimits())
		if err != nil {
			return contracts.Result{}, localizeFailure(messages, language, params, err, sessionChangesFailures())
		}
		return marshalChanges(sessionChangesView{Session: name, BaseSource: baseSource(sess), Changes: changes, sessionReviewExtras: extras})
	}).Reach(contracts.UIReachAll()).Role(contracts.RoleMember).Sessions(contracts.SessionAsks).SessionParam(paramName).Param(paramName, clitext.CmdParamSessionName, true).Param(paramSummary, clitext.CmdParamSessionChangesSummary, false)
}

func localChangesDir(messages *clitext.Messages, language i18n.Language, sess state.Session, params clitext.Params, remote, noDir sessionRefusalError) (string, error) {
	if sess.Host != "" {
		return "", messages.Failure(language, remote, remote.key, params)
	}
	dir := sessionDir(sess)
	if dir == "" {
		return "", messages.Failure(language, noDir, noDir.key, params)
	}
	return dir, nil
}

func marshalChanges(view any) (contracts.Result, error) {
	b, err := json.Marshal(view)
	return contracts.DataResult(string(b)), err
}

func sessionChangesFailures() []failureCause {
	return []failureCause{
		{sessiondiff.ErrNoBase, clitext.SessionChangesNoBase},
		{sessiondiff.ErrStaleBase, clitext.WorktreeBaseStale},
		{sessiondiff.ErrDiffShape, clitext.SessionChangesShape},
		{sessiondiff.ErrGit, clitext.SessionChangesGit},
		{gitref.ErrLooksLikeFlag, clitext.SessionChangesBadBase},
	}
}

func baseSource(sess state.Session) string {
	if sess.Base != "" {
		return baseSourceRecorded
	}
	return baseSourceInferred
}

type sessionChangesView struct {
	sessiondiff.Changes
	sessionReviewExtras

	Session    string `json:"session"`
	BaseSource string `json:"baseSource"`
}

type sessionChangesSummaryView struct {
	sessiondiff.Summary
	sessionReviewExtras

	Session    string `json:"session"`
	BaseSource string `json:"baseSource"`
}
