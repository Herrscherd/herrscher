package manage

import (
	"slices"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/declaration"
)

const hostVariablePrefix = "HERRSCHER_"

var (
	// ErrSetupName reports a plugin whose kind already names a section of the setup.
	ErrSetupName = clitext.SentinelError("another section of the setup has this name")
	// ErrSetupModuleTaken reports two plugins that declare the same module.
	ErrSetupModuleTaken = clitext.SentinelError("another plugin declares this setup module")
	// ErrSetupHostVariable reports a plugin that asks the setup to write a variable of the host.
	ErrSetupHostVariable = clitext.SentinelError("the setup of a plugin may not write a variable of herrscher")
)

// ValidateSetups checks the setup every plugin declares, and reports the first that is invalid.
func ValidateSetups(plugins []contracts.Plugin) error {
	names := map[string]bool{sectionModules: true, sectionRoute: true, sectionConnections: true, setupCheckVerb: true, kindNone: true}
	modules := make(map[string]bool)
	for index := range plugins {
		plugin := &plugins[index]
		if plugin.Setup == nil {
			continue
		}
		if err := validateSetup(plugin, names, modules); err != nil {
			return &declaration.Error{Plugin: plugin.Manifest.Kind, Err: err}
		}
	}
	return nil
}

func validateSetup(plugin *contracts.Plugin, names, modules map[string]bool) error {
	if err := contracts.ValidateSetup(plugin); err != nil {
		return err
	}
	kind, module := plugin.Manifest.Kind, plugin.Setup.Module
	if kind == "" || names[kind] {
		return ErrSetupName
	}
	if modules[module] {
		return ErrSetupModuleTaken
	}
	names[kind], modules[module] = true, true
	for _, field := range (&setupModule{plugin: plugin}).fields() {
		if strings.HasPrefix(field.Env, hostVariablePrefix) || slices.Contains(setupEnvKeys(nil), field.Env) {
			return ErrSetupHostVariable
		}
	}
	return nil
}
