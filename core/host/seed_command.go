package host

import (
	"math"
	"path/filepath"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/internal/launchcmd"
)

const (
	settingCmd      = "cmd"
	unrankedBackend = math.MaxInt
)

// DefaultCommand is the command a session runs when it names none: the configured one, then the one of the backend of the kind preferred, then the one of the installed backend that comes first in the usage panels.
func DefaultCommand(configured, preferred string, plugins []contracts.Plugin) (string, error) {
	if configured != "" {
		return configured, nil
	}
	first, rank := "", unrankedBackend
	for idx := range plugins {
		command := backendCommand(&plugins[idx])
		if command == "" {
			continue
		}
		if plugins[idx].Manifest.Kind == preferred {
			return command, nil
		}
		if own := panelRank(plugins[idx].Declaration); first == "" || own < rank {
			first, rank = command, own
		}
	}
	if first == "" {
		return "", errNoBackendPlugin
	}
	return first, nil
}

func panelRank(declared *contracts.BackendDeclaration) int {
	if declared == nil || declared.Usage.Name == "" {
		return unrankedBackend
	}
	return declared.Usage.Order
}

func backendCommand(plugin *contracts.Plugin) string {
	if plugin.Backend == nil {
		return ""
	}
	for index := range plugin.Manifest.Config {
		if setting := &plugin.Manifest.Config[index]; setting.Key == settingCmd {
			return setting.Default
		}
	}
	return ""
}

func vendorOfCmd(cmd string, plugins []contracts.Plugin) string {
	first := launchcmd.Binary(cmd)
	if first == "" {
		return ""
	}
	binary := filepath.Base(first)
	for idx := range plugins {
		if backendCommand(&plugins[idx]) == binary {
			return plugins[idx].Manifest.Kind
		}
	}
	return ""
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return ""
}
