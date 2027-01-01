package hosted

import (
	"context"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/connectors"
)

type operator struct {
	family *Family
}

func (o operator) Reaches(session string) bool { return o.family.needs.Voice.Reaches(session) }

func (o operator) Ready() error { return o.family.needs.Posts.Ready() }

func (o operator) SendLink(ctx context.Context, session string, link connectors.SignInLink) (connectors.Withdrawal, error) {
	code := contracts.CodeConnectorSignIn
	if link.Browser {
		code = contracts.CodeConnectorSignInOAuth
	}
	return o.family.needs.Posts.Link(ctx, session, o.family.notice(code, link.Instance.Name, contracts.Text(noticeKind, link.Instance.Kind), contracts.Text(noticeLink, link.URL)))
}

func (o operator) LinkStays(ctx context.Context, session, instance string) {
	o.family.needs.Voice.Tell(ctx, session, o.family.notice(contracts.CodeConnectorSignInLinkStays, instance))
}

func (o operator) Ask(session string, request connectors.AddRequest) error {
	command := o.family.needs.TerminalAdd(o.family.name, request)
	return o.family.needs.Voice.Ask(session, o.family.notice(contracts.CodeConnectorAddRequested, request.Name.String(), contracts.Text(noticeKind, request.Kind.Name), contracts.Text(noticeCommand, command)))
}

func (o operator) Texts(session string) func(key string, params map[string]any) string {
	return o.family.needs.Texts(o.family.needs.Voice.Language(session))
}
