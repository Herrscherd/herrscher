package agentlaunch

import (
	"github.com/Herrscherd/herrscher/core/accounts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/state/sessionstore"
)

// LocalProfiles are the account profiles kept on this machine.
func LocalProfiles(messages *clitext.Messages) sessionstore.Profiles {
	return sessionstore.Profiles{
		Open: func() (accounts.Store, error) { return accounts.Open(messages, "") },
		Home: func() (string, error) { return accounts.Home(messages) },
	}
}
