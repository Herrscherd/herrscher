package declaration

import (
	"github.com/Herrscherd/herrscher-contracts/plugin"
)

// ValidatePlugins checks the settings every plugin declares, and reports the first that is invalid.
func ValidatePlugins(plugins []plugin.Plugin) error {
	for index := range plugins {
		declared := &plugins[index]
		if err := plugin.ValidateSettings(declared); err != nil {
			return &Error{Plugin: declared.Manifest.Kind, Err: err}
		}
	}
	return nil
}
