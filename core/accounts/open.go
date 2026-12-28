package accounts

import (
	"os"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
)

// Home returns the home folder of the person running this process.
func Home(messages *clitext.Messages) (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", messages.CausedFailure(i18n.English, err, clitext.AccountHome, nil)
	}
	return home, nil
}

// Open returns the store of the profiles kept in the given folder, in the home of the person running this process when it is empty.
func Open(messages *clitext.Messages, root string) (Store, error) {
	if root != "" {
		return Store{Root: root}, nil
	}
	home, err := Home(messages)
	if err != nil {
		return Store{}, err
	}
	return Store{Root: DefaultRoot(home)}, nil
}
