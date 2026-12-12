package declaration

import (
	"cmp"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

// ValidatePlugins checks the settings and the interface every plugin declares, and reports the first that is invalid.
func ValidatePlugins(plugins []contracts.Plugin) error {
	for index := range plugins {
		plugin := &plugins[index]
		if err := cmp.Or(contracts.ValidateSettings(plugin), contracts.ValidateUI(plugin)); err != nil {
			return &Error{Plugin: plugin.Manifest.Kind, Err: err}
		}
	}
	return nil
}
