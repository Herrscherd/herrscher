package host

import (
	"context"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/forge"
	"github.com/Herrscherd/herrscher/core/internal/sessiondiff"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const (
	verbPreReview = "pre-review"
	paramAxes     = "axes"
)

func sessionPreReviewVerb(name func(string) contracts.Name, messages *clitext.Messages, lang languageSource, store *state.State) contracts.LeafNode {
	return contracts.Leaf(name(verbPreReview), contracts.EffectSend, func(ctx context.Context, input contracts.Input) (contracts.Result, error) {
		target := input.Get(paramName)
		sess, ok := store.FindSession(target)
		if !ok {
			return contracts.Result{}, &NotFoundError{Kind: kindSession, Name: target}
		}
		language := clitext.CallerLanguage(ctx, lang)
		params := clitext.Printable(clitext.Params{clitext.ParamName: target})
		checkout := gitCheckoutOf(sess)
		err := checkout.Local()
		if err != nil {
			return contracts.Result{}, explainReview(messages, language, err, params)
		}
		axes, err := forge.ParseAxes(input.Get(paramAxes))
		if err != nil {
			return contracts.Result{}, messages.Failure(language, err, clitext.SessionPreReviewAxes, clitext.Printable(clitext.Params{clitext.ParamValue: input.Get(paramAxes)}))
		}
		head, err := sessiondiff.Head(ctx, checkout.Dir)
		if err != nil {
			return contracts.Result{}, explainReview(messages, language, err, params)
		}
		err = store.SetPreReview(target, state.PreReview{Commit: head, Axes: axes})
		if err != nil {
			return contracts.Result{}, err
		}
		return cli.Data(messages.Text(language, clitext.SessionPreReviewRecorded, params))
	}).
		SessionParam(paramName).
		Param(paramName, clitext.CmdParamSessionName, true).
		ValueParam(paramAxes, clitext.CmdParamSessionPreReviewAxes, true).
		Sessions(contracts.SessionAll).
		Access(authz.SessionResource)
}
