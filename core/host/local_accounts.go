package host

import (
	"context"

	"github.com/Herrscherd/herrscher/core/agentlaunch"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/session/account"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/state/hostview"
	"github.com/Herrscherd/herrscher/core/internal/state/sessionstore"
)

type bridgeRestarter interface {
	RestartBridge(name string) error
}

func newAccountDesk(messages *clitext.Messages, store *state.State, sessions *sessionTable, placer hostview.Placer, bridges bridgeRestarter) *account.Desk {
	return account.New(account.Needs{
		Sessions: sessionstore.Accounts{Store: store},
		Profiles: agentlaunch.LocalProfiles(messages),
		Claim:    sessions.ClaimTurnSlot,
		Ends:     placer.AccountEnd,
		Restart:  restartOf(bridges),
	})
}

func restartOf(bridges bridgeRestarter) func(ctx context.Context, name string) error {
	return func(_ context.Context, name string) error {
		if bridges == nil {
			return nil
		}
		return bridges.RestartBridge(name)
	}
}
