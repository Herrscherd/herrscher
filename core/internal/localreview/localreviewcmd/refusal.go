package localreviewcmd

import (
	"context"
	"errors"
	"strconv"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/localreview"
)

type phrase struct {
	cause  error
	key    clitext.Key
	params clitext.Params
}

func (c commands) explain(ctx context.Context, input contracts.Input, err error) error {
	if unknown, found := errors.AsType[*localreview.UnknownSessionError](err); found {
		return c.UnknownSession(unknown.Session)
	}
	language := clitext.CallerLanguage(ctx, c.Language)
	if malformed, found := errors.AsType[*localreview.AxesError](err); found {
		return c.Messages.Failure(language, malformed.Cause, clitext.SessionPreReviewAxes, clitext.Printable(clitext.Params{clitext.ParamValue: malformed.Text}))
	}
	for _, known := range phrases(input) {
		if errors.Is(err, known.cause) {
			return c.Messages.Failure(language, err, known.key, clitext.Printable(known.params))
		}
	}
	return err
}

func phrases(input contracts.Input) []phrase {
	named := clitext.Params{clitext.ParamName: input.Get(paramName)}
	return []phrase{
		{localreview.ErrRemote, clitext.SessionPreReviewRemote, named},
		{localreview.ErrNoWorktree, clitext.SessionPreReviewNoDir, named},
		{localreview.ErrUnreadable, clitext.SessionChangesGit, named},
		{localreview.ErrOtherAgent, clitext.SessionCommentOtherAgent, named},
		{localreview.ErrPath, clitext.SessionCommentPath, clitext.Params{clitext.ParamPath: input.Get(paramPath)}},
		{localreview.ErrLine, clitext.SessionCommentLine, nil},
		{localreview.ErrEmpty, clitext.SessionCommentEmpty, nil},
		{localreview.ErrTooLong, clitext.SessionCommentBody, clitext.Params{clitext.ParamMax: strconv.Itoa(localreview.MaxCommentBytes)}},
		{localreview.ErrLimit, clitext.SessionCommentLimit, clitext.Params{clitext.ParamName: input.Get(paramName), clitext.ParamMax: strconv.Itoa(localreview.MaxMessages)}},
		{localreview.ErrMissing, clitext.SessionCommentMissing, clitext.Params{clitext.ParamID: input.Get(paramComment)}},
		{localreview.ErrPersonThread, clitext.SessionCommentPerson, nil},
	}
}
