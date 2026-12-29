package manage

import (
	"cmp"
	"slices"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/plugin"
	"github.com/Herrscherd/herrscher/core/declaration"
	"github.com/Herrscherd/herrscher/core/localized"
)

const hostVariablePrefix = "HERRSCHER_"

var (
	// ErrSetupName reports a plugin whose kind already names a section of the setup.
	ErrSetupName = localized.CauseError("another section of the setup has this name")
	// ErrSetupModuleTaken reports two plugins that declare the same module.
	ErrSetupModuleTaken = localized.CauseError("another plugin declares this setup module")
	// ErrSetupHostVariable reports a plugin that asks the setup to write a variable of the host.
	ErrSetupHostVariable = localized.CauseError("the setup of a plugin may not write a variable of herrscher")
	// ErrSetupSystemVariable reports a plugin that asks the setup to write a variable of the system.
	ErrSetupSystemVariable = localized.CauseError("the setup of a plugin may not write a variable of the system")
	// ErrSetupVariableTaken reports a plugin that asks the setup to write a variable of another plugin.
	ErrSetupVariableTaken = localized.CauseError("another plugin reads this variable")
)

// ValidateSetups checks the setup every plugin declares, and reports the first that is invalid.
func ValidateSetups(plugins []plugin.Plugin) error {
	names := map[string]bool{sectionModules: true, sectionRoute: true, sectionConnections: true, setupCheckVerb: true, kindNone: true}
	modules := make(map[string]bool)
	for index := range plugins {
		declared := &plugins[index]
		if declared.Setup == nil {
			continue
		}
		if err := cmp.Or(validateSetup(declared, names, modules), validateSetupVariables(plugins, index)); err != nil {
			return &declaration.Error{Plugin: declared.Manifest.Kind, Err: err}
		}
	}
	return nil
}

func validateSetup(declared *plugin.Plugin, names, modules map[string]bool) error {
	if err := plugin.ValidateSetup(declared); err != nil {
		return err
	}
	kind, module := declared.Manifest.Kind, declared.Setup.Module
	if kind == "" || names[kind] {
		return ErrSetupName
	}
	if modules[module] {
		return ErrSetupModuleTaken
	}
	names[kind], modules[module] = true, true
	return nil
}

func validateSetupVariables(plugins []plugin.Plugin, index int) error {
	for _, field := range (&setupModule{plugin: &plugins[index]}).fields() {
		name := strings.ToUpper(field.Env)
		switch {
		case name == "":
		case strings.HasPrefix(name, hostVariablePrefix) || slices.Contains(setupEnvKeys(nil), name):
			return ErrSetupHostVariable
		case systemVariable(name):
			return ErrSetupSystemVariable
		case variableOfAnother(plugins, index, name):
			return ErrSetupVariableTaken
		}
	}
	return nil
}

func systemVariable(name string) bool {
	for _, prefix := range []string{"LD_", "DYLD_", "XDG_", "SSH_", "GIT_", "LC_"} {
		if strings.HasPrefix(name, prefix) {
			return true
		}
	}
	return slices.Contains([]string{
		"ALL_PROXY", "APPDATA", "BASH_ENV", "BROWSER", "COMSPEC", "EDITOR", "ENV", "GODEBUG", "HOME", "HTTPS_PROXY", "HTTP_PROXY",
		"IFS", "LANG", "LANGUAGE", "LOCALAPPDATA", "LOGNAME", "NODE_OPTIONS", "NO_PROXY", "PAGER", "PATH", "PATHEXT", "PERL5LIB",
		"PERL5OPT", "PROMPT_COMMAND", "PWD", "PYTHONHOME", "PYTHONPATH", "PYTHONSTARTUP", "RUBYLIB", "RUBYOPT", "SHELL",
		"SSL_CERT_DIR", "SSL_CERT_FILE", "SYSTEMROOT", "TEMP", "TERM", "TMP", "TMPDIR", "TZ", "USER", "USERPROFILE", "VISUAL",
	}, name)
}

func variableOfAnother(plugins []plugin.Plugin, index int, name string) bool {
	for other := range plugins {
		if other == index {
			continue
		}
		declared := &plugins[other]
		if slices.ContainsFunc(declared.Manifest.Config, func(setting contracts.Setting) bool { return strings.EqualFold(setting.Env, name) }) {
			return true
		}
		if declared.Setup != nil && slices.ContainsFunc((&setupModule{plugin: declared}).fields(), func(field plugin.SetupField) bool { return strings.EqualFold(field.Env, name) }) {
			return true
		}
	}
	return false
}
