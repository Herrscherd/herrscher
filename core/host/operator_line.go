package host

import (
	"context"
	"errors"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/connectors"
	"github.com/Herrscherd/herrscher/core/internal/connection/hosted"
	"github.com/Herrscherd/herrscher/core/internal/operatorpost"
)

type operatorLine interface {
	hosted.Voice
	Post(ctx context.Context, session string, notice contracts.Notice, ledger *operatorpost.Ledger) (connectors.Withdrawal, bool, error)
}

type offlineLine struct{}

func (offlineLine) Reaches(string) bool { return false }

func (offlineLine) Language(string) i18n.Language { return i18n.English }

func (offlineLine) Tell(context.Context, string, contracts.Notice) {}

func (offlineLine) Ask(string, contracts.Notice) error { return errEnvRequestUnheard }

func (offlineLine) Raise(func() []string, contracts.Notice) {}

func (offlineLine) Post(context.Context, string, contracts.Notice, *operatorpost.Ledger) (connectors.Withdrawal, bool, error) {
	return nothingToWithdraw, false, nil
}

type daemonLine struct {
	sessions  *sessionTable
	languages spokenLanguages
}

func (l daemonLine) Reaches(session string) bool { return l.sessions.reachesOperator(session) }

func (l daemonLine) Language(session string) i18n.Language { return l.languages.ofSession(session) }

func (l daemonLine) Tell(ctx context.Context, session string, notice contracts.Notice) {
	l.sessions.Tell(ctx, session, notice)
}

func (l daemonLine) Ask(session string, notice contracts.Notice) error {
	l.sessions.notices.Announce(session, notice)
	return nil
}

func (l daemonLine) Raise(sessions func() []string, notice contracts.Notice) {
	l.sessions.raise(sessions, notice)
}

func (l daemonLine) Post(ctx context.Context, session string, notice contracts.Notice, ledger *operatorpost.Ledger) (connectors.Withdrawal, bool, error) {
	withdraw, posted, err := l.sessions.postToOperator(ctx, session, notice, operatorpost.Wait{}, ledger)
	if errors.Is(err, operatorpost.ErrLinkUnrecorded) {
		l.sessions.notices.Announce(session, contracts.Notice{Code: contracts.CodeConnectorLinkUnrecorded})
	}
	return withdraw, posted, err
}

func nothingToWithdraw(context.Context) bool { return true }
