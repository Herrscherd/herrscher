package operatorterminal

import (
	"context"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/access/whoamicmd"
)

// Whoami answers `herrscher whoami` without a daemon: the identity git describes for the current directory, as a report or as JSON.
func Whoami(ctx context.Context, messages *clitext.Messages, lang i18n.Language, asJSON bool) (string, error) {
	return cli.Render(messages, whoamicmd.FromGit(ctx), nil, asJSON, lang)
}

// ParseWhoami analyses the whoami arguments against the declaration of the whoami command, without any daemon state.
func ParseWhoami(messages *clitext.Messages, args []string) (contracts.Input, error) {
	return whoamicmd.Parse(messages, args)
}
