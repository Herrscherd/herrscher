package main

import (
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/host"
	"github.com/Herrscherd/herrscher/core/operatorterminal"
)

func TestRootTerminalRunsCoverEveryTerminalCommand(t *testing.T) {
	messages := clitext.NewMessages()
	runs := rootTerminalRuns(host.RuntimeLayout{}, messages)
	if _, err := operatorterminal.NewRegistry(messages, runs, i18n.English); err != nil {
		t.Fatal(err)
	}
}
