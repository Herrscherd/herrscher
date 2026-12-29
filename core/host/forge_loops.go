package host

import (
	cryptorand "crypto/rand"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/forge"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/envx"
	"github.com/Herrscherd/herrscher/core/internal/ciloop"
	"github.com/Herrscherd/herrscher/core/internal/noticefeed"
	"github.com/Herrscherd/herrscher/core/internal/reviewloop"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const envReviewAuthors = "HERRSCHER_REVIEW_AUTHORS"

type reviewStore interface {
	sessionFinder
	reviewloop.Sessions
}

func languageOfSessions(store sessionFinder, operator languageSource) func(session string) i18n.Language {
	return func(session string) i18n.Language {
		return namedSessionLanguage(store, session, operator())
	}
}

func newReviewLoop(messages *clitext.Messages, lang languageSource, store reviewStore, seed func(session, task string) bool) *reviewloop.Loop {
	return reviewloop.New(reviewloop.Needs{
		Messages: messages,
		Language: languageOfSessions(store, lang),
		Sessions: store,
		Seed:     seed,
		Trust:    reviewTrust(),
		Now:      time.Now,
		Limit:    forgeLimit,
	})
}

func reviewTrust() reviewloop.Trust {
	return reviewloop.NewTrust(envx.List(envx.Getenv(envReviewAuthors)))
}

func newCILoop(messages *clitext.Messages, lang languageSource, store *state.State, notices *noticefeed.Feed, seed func(session, task string) bool, notify func(session string, notice contracts.Notice) bool) *ciloop.Loop {
	return ciloop.New(ciloop.Needs{
		Messages: messages,
		Language: languageOfSessions(store, lang),
		Sessions: store,
		Seed:     seed,
		Notify:   notify,
		Red: func(session string, pull forge.PullRequest, red ciloop.Red) {
			notices.FleetAbout(session, red.Notice(session, pull))
		},
		Entropy: cryptorand.Reader,
		Limit:   forgeLimit,
	})
}
