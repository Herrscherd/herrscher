// Package backends decides which installed backend a session runs on, and with which command.
package backends

import (
	"math"
	"path/filepath"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/internal/launchcmd"
)

const (
	commandSetting = "cmd"
	unranked       = math.MaxInt
)

// DefaultCommand is the command a session runs when it names none: the configured one, then the one of the backend of the kind preferred, then the one of the installed backend that comes first in the usage panels.
func DefaultCommand(configured, preferred string, installed []contracts.Plugin) (string, error) {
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

func panelRank(declared *contracts.BackendDeclaration) int {
	if declared == nil || declared.Usage.Name == "" {
		return unranked
	}
	return declared.Usage.Order
}

func commandOf(plugin *contracts.Plugin) string {
	if plugin.Backend == nil {
		return ""
	}
	for index := range plugin.Manifest.Config {
		if setting := &plugin.Manifest.Config[index]; setting.Key == commandSetting {
			return setting.Default
		}
	}
	return ""
}

func ownerOf(cmd string, installed []contracts.Plugin) string {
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

func commandFor(kind, cmd string, installed []contracts.Plugin) string {
	if owner := ownerOf(cmd, installed); owner != "" && owner != kind {
		return ""
	}
	return cmd
}
