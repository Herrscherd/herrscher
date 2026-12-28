package operatorterminal

import (
	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/statedir"
)

// ConfiguredSource returns the source checkout set live with set source, else the one config.json declares, and "" when neither does.
func ConfiguredSource() (string, error) {
	live, err := state.ReadState(statedir.DefaultStatePath())
	if err != nil {
		return "", err
	}
	if path := live.SourceDir(); path != "" {
		return path, nil
	}
	cfg, err := config.Load(config.DefaultPath())
	if err != nil {
		return "", err
	}
	return cfg.Source, nil
}
