package admission

import (
	"context"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/approval/approvaldesk"
	"github.com/Herrscherd/herrscher/core/internal/approval/approvalview"
	"github.com/Herrscherd/herrscher/core/internal/approval/consent"
)

func (g *Gate) escalate(ctx context.Context, call Call) (Grant, error) {
	session := call.Principal.Session
	req := approval.Request{Tool: approval.VerbTool, Subject: g.Subject(call), Shown: g.Shown(call)}
	decision, cause := g.Consent.DecideVerb(ctx, session, req)
	if decision != approval.Allow {
		g.Announce(session, refusedNotice(g.Consent, cause, strings.Join(call.Path, " ")))
		return Grant{}, Denied(g.Consent.DenialText(cause, approvalview.Describe(req)))
	}
	restarts, err := g.admitRestart(session, call.Path)
	if err != nil {
		return Grant{}, err
	}
	return Grant{Session: session, Subject: req.Shown, Means: Asked, Restarts: restarts}, nil
}

func refusedNotice(asked *consent.Broker, cause approvaldesk.Denial, verb string) contracts.Notice {
	return contracts.Notice{Code: contracts.CodeSelfToolsRefused, Args: []contracts.Arg{contracts.Text(clitext.ParamSubject, verb), contracts.Text(clitext.ParamDetail, withoutHostHead(asked.DenialText(cause, verb)))}}
}

func withoutHostHead(text string) string {
	for _, head := range []string{"herrscher : ", "herrscher: "} {
		if rest, found := strings.CutPrefix(text, head); found {
			return rest
		}
	}
	return text
}
