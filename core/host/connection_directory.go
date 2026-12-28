package host

import (
	"github.com/Herrscherd/herrscher/core/accounts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/internal/connection"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

type connectionSources struct {
	configPath string
	accounts   string
	partDir    string
	families   func() []string
}

func (s connectionSources) directory(messages *clitext.Messages, store *state.State) *connection.Directory {
	families := s.families
	if families == nil {
		families = func() []string { return nil }
	}
	return connection.New(connection.Needs{
		Messages: messages,
		Ledger:   store,
		Tokens:   connection.StoredTokens(),
		Accounts: func() ([]accounts.Profile, error) {
			profiles, err := accounts.Open(messages, s.accounts)
			if err != nil {
				return nil, err
			}
			return profiles.List()
		},
		Keys: func() (*config.KeysConfig, error) {
			cfg, err := config.Load(configPathOr(s.configPath))
			if err != nil {
				return nil, err
			}
			return cfg.Keys, nil
		},
		PartDir:  s.partDir,
		Families: families,
	})
}
