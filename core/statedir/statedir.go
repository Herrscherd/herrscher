// Package statedir says where the daemon keeps its files around its state file.
package statedir

import (
	"os"
	"path/filepath"

	"github.com/Herrscherd/herrscher/core/envx"
	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/outbox"
)

const (
	agentsFolder = "agents"
	usageFolder  = "usage"
	pricesFile   = "prices.json"
)

// DefaultStatePath returns the state file: the one of HERRSCHER_STATE_DIR, else the one of the user's configuration.
func DefaultStatePath() string {
	if folder := envx.Get("STATE_DIR"); folder != "" {
		return filepath.Join(folder, "state.json")
	}
	home, err := os.UserHomeDir()
	obs.LogCleanup(err)
	return filepath.Join(home, ".config", "herrscher", "state.json")
}

// Agents returns the folder of the agents beside a state file.
func Agents(statePath string) string {
	return filepath.Join(filepath.Dir(statePath), agentsFolder)
}

// DefaultAgents returns the folder of the agents beside the default state file.
func DefaultAgents() string {
	return Agents(DefaultStatePath())
}

// Usage returns the folder of the usage records beside a state file.
func Usage(statePath string) string {
	return UsageIn(filepath.Dir(statePath))
}

// UsageIn returns the folder of the usage records under the folder of the state.
func UsageIn(folder string) string {
	return filepath.Join(folder, usageFolder)
}

// Prices returns the file of the model prices beside a state file.
func Prices(statePath string) string {
	return filepath.Join(Usage(statePath), pricesFile)
}

// Outboxes returns the root of the turn outboxes of a state file, the default one when the path is empty.
func Outboxes(statePath string) (string, error) {
	if statePath == "" {
		statePath = DefaultStatePath()
	}
	return outbox.Root(statePath)
}
