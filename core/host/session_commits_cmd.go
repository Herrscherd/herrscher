package host

import (
	"context"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/gitref"
	"github.com/Herrscherd/herrscher/core/internal/sessiondiff"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

var (
	errSessionCommitsRemote = sessionRefusalError{clitext.SessionCommitsRemote}
	errSessionCommitsNoDir  = sessionRefusalError{clitext.SessionCommitsNoDir}
)

func sessionCommitsVerb(name func(string) contracts.Name, messages *clitext.Messages, lang languageSource, store *state.State) contracts.LeafNode {
	return contracts.Leaf(name("commits"), contracts.EffectRead, func(ctx context.Context, input contracts.Input) (contracts.Result, error) {
		name := input.Get(paramName)
		sess, ok := store.FindSession(name)
		if !ok {
			return contracts.Result{}, &NotFoundError{Kind: kindSession, Name: name}
		}
		language := clitext.CallerLanguage(ctx, lang)
		params := clitext.Printable(clitext.Params{clitext.ParamName: name})
		dir, err := localChangesDir(messages, language, sess, params, errSessionCommitsRemote, errSessionCommitsNoDir)
		if err != nil {
			return contracts.Result{}, err
		}
		commits, err := sessiondiff.Commits(ctx, dir, sess.Base)
		if err != nil {
			return contracts.Result{}, localizeFailure(messages, language, params, err, sessionCommitsFailures())
		}
		return marshalChanges(sessionCommitsView{Session: name, BaseSource: baseSource(sess), CommitList: commits})
	}).Reach(contracts.UIReachAll()).Role(contracts.RoleMember).Sessions(contracts.SessionAsks).SessionParam(paramName).Param(paramName, clitext.CmdParamSessionName, true)
}

func sessionCommitsFailures() []failureCause {
	return []failureCause{
		{sessiondiff.ErrNoBase, clitext.SessionChangesNoBase},
		{sessiondiff.ErrStaleBase, clitext.WorktreeBaseStale},
		{sessiondiff.ErrDiffShape, clitext.SessionCommitsShape},
		{sessiondiff.ErrGit, clitext.SessionCommitsGit},
		{gitref.ErrLooksLikeFlag, clitext.SessionCommitsBadBase},
	}
}

type sessionCommitsView struct {
	sessiondiff.CommitList

	Session    string `json:"session"`
	BaseSource string `json:"baseSource"`
}
