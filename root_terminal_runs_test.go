package main

import (
	"testing"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/host"
)

func TestRootTerminalRunsCoverEveryTerminalCommand(t *testing.T) {
	runs := rootTerminalRuns(host.RuntimeLayout{}, clitext.NewMessages(), host.NewMessages())
	if err := host.ValidateTerminalRuns(runs); err != nil {
		t.Fatal(err)
	}
}
