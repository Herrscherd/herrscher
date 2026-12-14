package host

import (
	"context"
	"encoding/json"
	"errors"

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
)

var (
	errSessionChangesRemote = sessionPRError{clitext.SessionChangesRemote}
	errSessionChangesNoDir  = sessionPRError{clitext.SessionChangesNoDir}
)

func sessionChangesVerb(messages *clitext.Messages, lang languageSource, store *state.State) contracts.Cmd {
	return contracts.New(nsSession, "changes").Reads().Reach(contracts.UIReachAll()).
		Help(clitext.CmdHelpSessionChanges).
		Param(paramName, clitext.CmdParamSessionChangesName, true).
		Do(func(ctx context.Context, in contracts.Input) (contracts.Result, error) {
			name := in.Get(paramName)
			sess, ok := store.FindSession(name)
			if !ok {
				return contracts.Result{}, &NotFoundError{Kind: kindSession, Name: name}
			}
			language := clitext.CallerLanguage(ctx, lang)
			params := clitext.Params{clitext.ParamName: escapeLine(name)}
			if sess.Host != "" {
				return contracts.Result{}, messages.Failure(language, errSessionChangesRemote, errSessionChangesRemote.key, params)
			}
			dir := sessionDir(sess)
			if dir == "" {
				return contracts.Result{}, messages.Failure(language, errSessionChangesNoDir, errSessionChangesNoDir.key, params)
			}
			changes, err := sessiondiff.Diff(ctx, dir, sess.Base, sessiondiff.DefaultLimits())
			if err != nil {
				return contracts.Result{}, sessionChangesFailure(messages, language, params, err)
			}
			b, err := json.Marshal(sessionChangesView{Session: name, BaseSource: baseSource(sess), Changes: changes})
			return contracts.DataResult(string(b)), err
		})
}

func sessionChangesFailure(messages *clitext.Messages, language i18n.Language, params clitext.Params, err error) error {
	switch {
	case errors.Is(err, sessiondiff.ErrNoBase):
		return messages.Failure(language, err, clitext.SessionChangesNoBase, params)
	case errors.Is(err, sessiondiff.ErrDiffShape):
		return messages.Failure(language, err, clitext.SessionChangesShape, params)
	case errors.Is(err, sessiondiff.ErrGit):
		return messages.Failure(language, err, clitext.SessionChangesGit, params)
	case errors.Is(err, gitref.ErrLooksLikeFlag):
		return messages.Failure(language, err, clitext.SessionChangesBadBase, params)
	default:
		return err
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

	Session    string `json:"session"`
	BaseSource string `json:"baseSource"`
}
