package host

import (
	"context"
	"errors"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/connectors"
	"github.com/Herrscherd/herrscher/core/connectors/connectorcmd"
	"github.com/Herrscherd/herrscher/core/internal/operatorpost"
)

const (
	noticeParamFamily   = "Family"
	noticeParamInstance = "Instance"
	noticeParamKind     = "Kind"
	noticeParamLink     = "Link"
	noticeParamCommand  = "Command"
)

type connectorOperator struct {
	family   string
	notices  *noticeSlot
	ledger   *operatorpost.Ledger
	messages *clitext.Messages
}

func (o connectorOperator) notice(code contracts.Code, instance string, args ...contracts.Arg) contracts.Notice {
	named := []contracts.Arg{contracts.Text(noticeParamFamily, o.family), contracts.Text(noticeParamInstance, instance)}
	return contracts.Notice{Code: code, Args: append(named, args...)}
}

func (o connectorOperator) Reaches(session string) bool { return o.notices.reachesOperator(session) }

func (o connectorOperator) Ready() error { return o.ledger.Verify() }

func (o connectorOperator) SendLink(ctx context.Context, session string, link connectors.SignInLink) (connectors.Withdrawal, error) {
	code := contracts.CodeConnectorSignIn
	if link.Browser {
		code = contracts.CodeConnectorSignInOAuth
	}
	notice := o.notice(code, link.Instance.Name, contracts.Text(noticeParamKind, link.Instance.Kind), contracts.Text(noticeParamLink, link.URL))
	withdraw, posted, err := o.notices.postToOperator(ctx, session, notice, o.ledger)
	switch {
	case posted:
		return withdraw, nil
	case errors.Is(err, operatorpost.ErrLinkUnconfirmed):
		return withdraw, operatorpost.ErrLinkUnconfirmed
	}
	return withdraw, connectors.ErrSignInNowhere
}

func (o connectorOperator) LinkStays(ctx context.Context, session, instance string) {
	o.notices.tellOperator(ctx, session, o.notice(contracts.CodeConnectorSignInLinkStays, instance))
}

func (o connectorOperator) Ask(session string, request connectors.AddRequest) error {
	command := connectorcmd.TerminalAdd(o.family, request)
	if !o.notices.send(session, o.notice(contracts.CodeConnectorAddRequested, request.Name.String(), contracts.Text(noticeParamKind, request.Kind.Name), contracts.Text(noticeParamCommand, command))) {
		return errEnvRequestUnheard
	}
	return nil
}

func (o connectorOperator) Texts(session string) func(key string, params map[string]any) string {
	return o.messages.External(o.notices.languageOf(session))
}

func (o connectorOperator) reconnect(ctx context.Context, session string, instance connectors.Instance) {
	o.notices.tellOperator(ctx, session, o.notice(contracts.CodeConnectorReconnect, instance.Name, contracts.Text(noticeParamKind, instance.Kind)))
}

func (o connectorOperator) reminderStuck(sessions []string, instance string) {
	o.notices.hold(o.notice(contracts.CodeConnectorWithdrawStuck, instance))
	if session, reached := operatorSession(o.notices, sessions); reached {
		o.notices.deliverHeldTo([]string{session})
	}
}
