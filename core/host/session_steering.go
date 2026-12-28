package host

import (
	"context"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/approval/approvaldesk"
	"github.com/Herrscherd/herrscher/core/internal/approval/approvalview"
	"github.com/Herrscherd/herrscher/core/internal/connection"
	"github.com/Herrscherd/herrscher/core/internal/session/mention"
	"github.com/Herrscherd/herrscher/core/internal/session/oneshot"
	"github.com/Herrscherd/herrscher/core/internal/session/queuecmd"
	"github.com/Herrscherd/herrscher/core/internal/session/sessioncmd"
)

func sessionSendLeaf(name func(string) contracts.Name, sessions *sessionTable) contracts.LeafNode {
	return sessioncmd.Send(name, sessioncmd.SendNeeds{
		Messages:    sessions.messages,
		Limit:       oneshot.MaxTimeout,
		RunsGateway: sessions.runsGateway,
		Submit:      sessions.SubmitFrom,
	})
}

func queueNeeds(messages *clitext.Messages, lang languageSource, recorded sessionFinder, sessions *sessionTable, mentions mention.Resolver) queuecmd.Needs {
	return queuecmd.Needs{
		Messages: messages,
		Language: lang,
		Recorded: recordedIn(recorded),
		Live:     &sessions.Table,
		Mentions: mentions,
	}
}

func steerNeeds(messages *clitext.Messages, lang languageSource, recorded sessionFinder, sessions *sessionTable) sessioncmd.SteerNeeds {
	return sessioncmd.SteerNeeds{
		Messages:    messages,
		Language:    lang,
		Recorded:    recordedIn(recorded),
		Live:        &sessions.Table,
		RunsGateway: sessions.runsGateway,
	}
}

func recordedIn(sessions sessionFinder) func(name string) bool {
	return func(name string) bool {
		_, found := sessions.FindSession(name)
		return found
	}
}

func sessionPickLeaf(names func(string) contracts.Name, messages *clitext.Messages, lang languageSource, access *connection.Access, approvals *approvaldesk.Desk, sessions *sessionTable) contracts.LeafNode {
	return sessioncmd.Pick(names, sessioncmd.PickNeeds{
		Messages: messages,
		Language: lang,
		Answer: func(ctx context.Context, name, value string) (bool, error) {
			if connection.IsPick(value) {
				return true, answerAccessPick(ctx, access, value)
			}
			return approvalview.AnswerPick(messages, approvals, name, value, approvalview.RemoteOrigin(ctx))
		},
		Choose: sessions.Pick,
	})
}
