package agenttools

import (
	"testing"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/config"
)

func TestHealthShowsThePluginWritesTypoAndTheAskInForce(t *testing.T) {
	configured := config.Config{Approvals: &config.ApprovalsConfig{PluginWrites: "alow"}}
	facts := Measured(cli.NewRegistry(clitext.NewMessages()), configured, func(string) string { return "" }, newDrift(presentAsS1()))()
	if facts.PluginWrites != config.PluginWritesAsk.String() || facts.PluginWritesUnknown != "alow" || facts.PluginWritesFrom != config.PluginWritesKey {
		t.Fatalf("self tools facts = %+v, want ask in force for alow in %s", facts, config.PluginWritesKey)
	}
}
