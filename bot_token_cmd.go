package main

import (
	"context"
	"os"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/operatorterminal"
)

func runBotToken(ctx context.Context, messages *clitext.Messages, args []string) error {
	text, err := operatorterminal.BotToken(ctx, messages, clitext.ClientLanguage(), args)
	if err != nil {
		return err
	}
	return writeCLIText(os.Stdout, text)
}
