package host

import (
	"context"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/sessiondiff"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/termpaint"
)

const (
	sessionFilesQueryParam   = "query"
	sessionFilesLimitParam   = "limit"
	sessionFilesDefaultLimit = 200
	sessionFilesMaxLimit     = 1000
)

func sessionFilesVerb(name func(string) contracts.Name, messages *clitext.Messages, lang languageSource, store *state.State) contracts.LeafNode {
	return contracts.Leaf(name("files"), contracts.EffectRead, func(ctx context.Context, input contracts.Input) (contracts.Result, error) {
		sessName := input.Get(paramName)
		sess, ok := store.FindSession(sessName)
		if !ok {
			return contracts.Result{}, &NotFoundError{Kind: kindSession, Name: sessName}
		}
		language := clitext.CallerLanguage(ctx, lang)
		params := clitext.Printable(clitext.Params{clitext.ParamName: sessName})
		dir, err := localChangesDir(messages, language, sess, params, errSessionChangesRemote, errSessionChangesNoDir)
		if err != nil {
			return contracts.Result{}, err
		}
		list, err := sessiondiff.ListFiles(ctx, dir, input.Get(sessionFilesQueryParam), sessionFilesLimit(input))
		if err != nil {
			return contracts.Result{}, localizeFailure(messages, language, params, err, sessionFilesFailures())
		}
		return cli.Rendered(list, func(*clitext.Messages, i18n.Language) (string, error) {
			return filesText(list), nil
		}), nil
	}).Reach(contracts.UIReachAll()).Role(contracts.RoleMember).Sessions(contracts.SessionAsks).SessionParam(paramName).
		Param(paramName, clitext.CmdParamSessionName, true).
		ValueParam(sessionFilesQueryParam, clitext.CmdParamSessionFilesQuery, false).
		ValueParam(sessionFilesLimitParam, clitext.CmdParamSessionFilesLimit, false)
}

func sessionFilesLimit(input contracts.Input) int {
	return min(cli.Limit(input, sessionFilesLimitParam, sessionFilesDefaultLimit), sessionFilesMaxLimit)
}

func sessionFilesFailures() []failureCause {
	return []failureCause{
		{sessiondiff.ErrGit, clitext.SessionChangesGit},
	}
}

func filesText(list sessiondiff.FileList) string {
	lines := make([]string, 0, len(list.Files))
	for _, file := range list.Files {
		lines = append(lines, termpaint.Escape(file).String())
	}
	return strings.Join(lines, "\n")
}
