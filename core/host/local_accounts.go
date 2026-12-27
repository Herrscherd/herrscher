package host

import (
	"context"
	"os"

	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/accounts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/session/account"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/state/hostview"
	"github.com/Herrscherd/herrscher/core/internal/state/sessionstore"
)

func localProfiles(messages *clitext.Messages) sessionstore.Profiles {
	return sessionstore.Profiles{
		Open: func() (accounts.Store, error) { return accountStore(messages, "") },
		Home: func() (string, error) { return userHome(messages) },
	}
}

func userHome(messages *clitext.Messages) (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", messages.CausedFailure(i18n.English, err, clitext.AccountHome, nil)
	}
	return home, nil
}

func newAccountDesk(messages *clitext.Messages, store *state.State, sessions *sessionTable, placer hostview.Placer) *account.Desk {
	return account.New(account.Needs{
		Sessions: sessionstore.Accounts{Store: store},
		Profiles: localProfiles(messages),
		Claim:    sessions.ClaimTurnSlot,
		Ends:     placer.AccountEnd,
		Restart:  restartBridge,
	})
}

func restartBridge(ctx context.Context, name string) error {
	restarter, running := restarterFrom(ctx)
	if !running {
		return nil
	}
	return restarter.RestartBridge(name)
}
