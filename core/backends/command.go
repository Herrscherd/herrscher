// Package backends decides which installed backend a session runs on, and with which command.
package backends

import (
	"math"
	"path/filepath"

	"github.com/Herrscherd/herrscher-contracts/backend"
	"github.com/Herrscherd/herrscher-contracts/plugin"
	"github.com/Herrscherd/herrscher/core/internal/launchcmd"
)

const (
	commandSetting = "cmd"
	unranked       = math.MaxInt
)

// DefaultCommand is the command a session runs when it names none: the configured one, then the one of the backend of the kind preferred, then the one of the installed backend that comes first in the usage panels.
func DefaultCommand(configured, preferred string, installed []plugin.Plugin) (string, error) {
	if configured != "" {
		return configured, nil
	}
	first, rank := "", unranked
	for idx := range installed {
		command := commandOf(&installed[idx])
		if command == "" {
			continue
		}
		if installed[idx].Manifest.Kind == preferred {
			return command, nil
		}
		if own := panelRank(installed[idx].Declaration); first == "" || own < rank {
			first, rank = command, own
		}
	}
	if first == "" {
		return "", ErrNone
	}
	return first, nil
}

func panelRank(declared *backend.Declaration) int {
	if declared == nil || declared.Usage.Name == "" {
		return unranked
	}
	return declared.Usage.Order
}

func commandOf(declaration *plugin.Plugin) string {
	if declaration.Backend == nil {
		return ""
	}
	for index := range declaration.Manifest.Config {
		if setting := &declaration.Manifest.Config[index]; setting.Key == commandSetting {
			return setting.Default
		}
	}
	return ""
}

func ownerOf(cmd string, installed []plugin.Plugin) string {
	first := launchcmd.Binary(cmd)
	if first == "" {
		return ""
	}
	binary := filepath.Base(first)
	for idx := range installed {
		if commandOf(&installed[idx]) == binary {
			return installed[idx].Manifest.Kind
		}
	}
	return ""
}

func commandFor(kind, cmd string, installed []plugin.Plugin) string {
	if owner := ownerOf(cmd, installed); owner != "" && owner != kind {
		return ""
	}
	return cmd
}
