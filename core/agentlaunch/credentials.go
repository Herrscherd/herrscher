package agentlaunch

import (
	"context"

	"github.com/Herrscherd/herrscher-contracts/plugin"
	"github.com/Herrscherd/herrscher/core/accounts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/connection"
	"github.com/Herrscherd/herrscher/core/internal/connection/launchenv"
	"github.com/Herrscherd/herrscher/core/internal/usagefeed"
	"github.com/Herrscherd/herrscher/core/startupsecret"
	"github.com/Herrscherd/herrscher/core/usage"
)

func (req Request) credentials(messages *clitext.Messages) *launchenv.Environment {
	return launchenv.New(launchenv.Needs{
		Messages: messages,
		Profiles: func() (accounts.Store, error) { return accounts.Open(messages, req.AccountRoot) },
		Tokens:   connection.StoredTokens(),
		Keys:     req.Keys,
		Holder:   req.Holder,
		Gateway:  startupsecret.GatewayCreds,
	}, launchenv.Launch{Account: req.Account, Connection: req.Connection, Session: req.Session, Person: req.Person})
}

func (req Request) quotaOf(declared plugin.Plugin) launchenv.Quota {
	if declared.Limits == nil {
		return nil
	}
	return func(ctx context.Context, credential launchenv.Credential) launchenv.Standing {
		target := usagefeed.LimitTarget(declared, credential.Profile, false, credential.Getenv, req.Models)
		target.Credential = credential.Fingerprint
		switch read := req.limitsCache().Read(ctx, []usage.Target{target})[0]; {
		case read.Refused():
			return launchenv.Refused
		case read.Spent():
			return launchenv.Spent
		default:
			return launchenv.Open
		}
	}
}

func (req Request) limitsCache() *usage.LimitsCache {
	if req.Limits != nil {
		return req.Limits
	}
	return usagefeed.NewLimitsCache()
}
