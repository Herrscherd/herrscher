package host

import (
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/mcp/mcpregistry"
	"github.com/Herrscherd/herrscher/core/vault"
)

func idleTable() *sessionTable {
	return newSessionTable(tableNeeds{messages: clitext.NewMessages()})
}

func giveLocalSources(sessions *sessionTable, options Options) {
	sessions.keeper = mcpregistry.NewKeeper(vault.DefaultDir())
	sessions.memories = options.memorySource(sessions.messages)
}
