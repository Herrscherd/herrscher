package host

import (
	"errors"

	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/sessiondiff"
	"github.com/Herrscherd/herrscher/core/internal/sessiongit"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

type reviewRefusal struct {
	cause error
	key   clitext.Key
}

func explainReview(messages *clitext.Messages, language i18n.Language, err error, params clitext.Params) error {
	for _, known := range reviewRefusals() {
		if errors.Is(err, known.cause) {
			return messages.Failure(language, err, known.key, params)
		}
	}
	return err
}

func reviewRefusals() []reviewRefusal {
	return []reviewRefusal{
		{sessiongit.ErrRemote, clitext.SessionPreReviewRemote},
		{sessiongit.ErrNoDir, clitext.SessionPreReviewNoDir},
		{sessiondiff.ErrGit, clitext.SessionChangesGit},
		{errSessionCommentOther, clitext.SessionCommentOtherAgent},
		{state.ErrLineCommentPath, clitext.SessionCommentPath},
		{state.ErrLineCommentLine, clitext.SessionCommentLine},
		{state.ErrLineCommentEmpty, clitext.SessionCommentEmpty},
		{state.ErrLineCommentBody, clitext.SessionCommentBody},
		{state.ErrLineCommentLimit, clitext.SessionCommentLimit},
		{state.ErrLineCommentMissing, clitext.SessionCommentMissing},
		{state.ErrLineCommentPerson, clitext.SessionCommentPerson},
	}
}
