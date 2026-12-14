package declaration

import (
	contracts "github.com/Herrscherd/herrscher-contracts"
)

// ValidatePlugins checks the settings every plugin declares, and reports the first that is invalid.
func ValidatePlugins(plugins []contracts.Plugin) error {
	for index := range plugins {
		plugin := &plugins[index]
		if err := contracts.ValidateSettings(plugin); err != nil {
			return &Error{Plugin: plugin.Manifest.Kind, Err: err}
		}
	}
	return nil
}
