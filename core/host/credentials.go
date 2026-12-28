package host

import (
	"context"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/accounts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/connection"
	"github.com/Herrscherd/herrscher/core/internal/connection/launchenv"
	"github.com/Herrscherd/herrscher/core/internal/usagefeed"
	"github.com/Herrscherd/herrscher/core/startupsecret"
	"github.com/Herrscherd/herrscher/core/usage"
)

func (req BackendRequest) credentials(messages *clitext.Messages) *launchenv.Environment {
	return launchenv.New(launchenv.Needs{
		Messages: messages,
		Profiles: func() (accounts.Store, error) { return accounts.Open(messages, req.AccountRoot) },
		Tokens:   connection.StoredTokens(),
		Keys:     req.Keys,
		Holder:   req.holder,
		Gateway:  startupsecret.GatewayCreds,
	}, launchenv.Launch{Account: req.Account, Connection: req.Connection, Session: req.Session, Person: req.Person})
}

func (req BackendRequest) quotaOf(plugin contracts.Plugin) launchenv.Quota {
	if plugin.Limits == nil {
		return nil
	}
	return func(ctx context.Context, credential launchenv.Credential) launchenv.Standing {
		target := usagefeed.LimitTarget(plugin, credential.Profile, false, credential.Getenv, req.Models)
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

func (req BackendRequest) limitsCache() *usage.LimitsCache {
	if req.Limits != nil {
		return req.Limits
	}
	return usagefeed.NewLimitsCache()
}
