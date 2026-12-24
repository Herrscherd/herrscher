package main

import (
	"context"
	"errors"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/host"
)

func TestMCPWeightRoutesToTheWeightVerbNotTheSessionServer(t *testing.T) {
	t.Setenv(host.SessionCommandSocketVar, "")
	t.Setenv("HERRSCHER_STATE_DIR", t.TempDir())
	t.Setenv("HOME", t.TempDir())
	err := runMCP(context.Background(), host.RuntimeLayout{}, clitext.NewMessages(), clitext.NewMessages(), []string{mcpWeightSubcommand})
	if errors.Is(err, errNoSessionSocket) {
		t.Fatalf("runMCP(weight) = %v, the weight verb fell back to the session MCP server", err)
	}
	if errors.Is(err, errUnknownArgument) {
		t.Fatalf("runMCP(weight) = %v, the weight verb was refused as an unknown argument", err)
	}
	t.Logf("runMCP(weight) = %v", err)
}

func TestMCPRelayUsageErrorIsLocalized(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("LANG", "fr_FR.UTF-8")
	messages := clitext.NewMessages()
	err := runMCPRelay(context.Background(), host.RuntimeLayout{}, messages, clitext.NewMessages(), nil)
	french, textErr := messages.Text(i18n.French, clitext.MCPErrRelayArgs, clitext.Params{})
	if textErr != nil {
		t.Fatalf("catalogue text: %v", textErr)
	}
	if err == nil || err.Error() != french {
		t.Fatalf("runMCPRelay() = %v, want the French usage text %q", err, french)
	}
}
