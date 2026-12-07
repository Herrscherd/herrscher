package host

import (
	"context"
	"encoding/json"
	"errors"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/sessiondiff"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

var errSessionChangesRemote = sessionPRError{clitext.SessionChangesRemote}

func sessionChangesVerb(messages *clitext.Messages, lang languageSource, store *state.State) contracts.Cmd {
	return contracts.New(nsSession, "changes").Reads().
		Help(clitext.CmdHelpSessionChanges).
		Param(paramName, clitext.CmdParamSessionChangesName, true).
		Do(func(ctx context.Context, in contracts.Input) (contracts.Result, error) {
			name := in.Get(paramName)
			sess, ok := store.FindSession(name)
			if !ok {
				return contracts.Result{}, &NotFoundError{Kind: kindSession, Name: name}
			}
			if sess.Host != "" {
				return contracts.Result{}, messages.Failure(clitext.CallerLanguage(ctx, lang), errSessionChangesRemote, errSessionChangesRemote.key, clitext.Params{clitext.ParamName: escapeLine(name)})
			}
			changes, err := sessiondiff.Diff(ctx, sessionDir(sess), sessiondiff.DefaultLimits())
			if errors.Is(err, sessiondiff.ErrNoBase) {
				return contracts.Result{}, messages.Failure(clitext.CallerLanguage(ctx, lang), err, clitext.SessionChangesNoBase, clitext.Params{clitext.ParamName: escapeLine(name)})
			}
			if err != nil {
				return contracts.Result{}, err
			}
			b, err := json.Marshal(sessionChangesView{Session: name, Changes: changes})
			return contracts.DataResult(string(b)), err
		})
}

type sessionChangesView struct {
	sessiondiff.Changes

	Session string `json:"session"`
}
