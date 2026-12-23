package manager

import (
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
)

func staticText(text string) func(*clitext.Messages, i18n.Language) (string, error) {
	return func(*clitext.Messages, i18n.Language) (string, error) { return text, nil }
}
