package host

import (
	"os"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/mcp/mcpregistry"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/vault"
)

func idleTable() *sessionTable {
	return newSessionTable(tableNeeds{messages: clitext.NewMessages(), store: state.NewStateWith("idle-state.json", discardWrite)})
}

func discardWrite(string, []byte, os.FileMode) error { return nil }

func giveLocalSources(sessions *sessionTable, options Options) {
	sessions.keeper = mcpregistry.NewKeeper(vault.DefaultDir())
	sessions.memories = options.memorySource(sessions.messages)
}
