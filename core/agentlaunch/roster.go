package agentlaunch

import (
	"log/slog"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/agent"
)

// NewRoster builds a RosterProvider over the agent homes under root.
func NewRoster(messages *clitext.Messages, root string) contracts.RosterProvider {
	return agent.Delegates{Store: agent.NewStore(root), Messages: messages, Log: slog.Default()}
}
