package host

import (
	"log/slog"
	"path/filepath"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/agent"
)

// DefaultAgentsRoot returns the directory holding agent homes, derived the same
// way the daemon derives it (the "agents" dir beside the state file), so the
// separate bridge process resolves the identical roster the coordinator sees.
func DefaultAgentsRoot() string {
	return filepath.Join(filepath.Dir(DefaultStatePath()), agentsDirName)
}

// NewRoster builds a RosterProvider over the agent homes under root.
func NewRoster(messages *clitext.Messages, root string) contracts.RosterProvider {
	return agent.Delegates{Store: agent.NewStore(root), Messages: messages, Log: slog.Default()}
}
