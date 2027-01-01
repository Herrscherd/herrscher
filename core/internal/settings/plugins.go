package settings

import (
	"context"
	"slices"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/plugin"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/envfile"
	"github.com/Herrscherd/herrscher/core/localized"
	"github.com/Herrscherd/herrscher/core/vault"
)

var (
	// ErrNoPlugin reports a kind no installed plugin has.
	ErrNoPlugin = localized.NewSentinel(clitext.HostFaultSettingsNoPlugin, "no installed plugin has this kind")
	// ErrUndeclared reports a key the plugin declares no setting for.
	ErrUndeclared = localized.NewSentinel(clitext.HostFaultSettingsUndeclared, "the plugin declares no setting with this key")
	// ErrNoVariable reports a setting whose plugin names no variable to keep it in.
	ErrNoVariable = localized.NewSentinel(clitext.HostFaultSettingsNoEnv, "the setting names no environment variable, so the daemon has nowhere to keep its value")
	// ErrSecretName reports a secret setting whose variable has a plain name.
	ErrSecretName = localized.NewSentinel(clitext.HostFaultSettingSecretName, "a secret setting needs a secret variable name, such as one ending in _TOKEN: otherwise its value would sit in clear in the settings file")
)

// Plugins are the settings the installed plugins declare, each kept in the variable its plugin names.
type Plugins struct {
	installed func() []plugin.Plugin
	variables *Variables
}

// Value is what one setting holds. A secret never carries its value, only whether it is set.
type Value struct {
	Key    string
	Secret bool
	Set    bool
	Value  string
}

// NewPlugins returns the settings of the plugins installed lists, kept in variables.
func NewPlugins(installed func() []plugin.Plugin, variables *Variables) *Plugins {
	return &Plugins{installed: installed, variables: variables}
}

// IsSecret reports whether the value of setting must never be shown.
func IsSecret(setting *contracts.Setting) bool {
	return setting.Kind == contracts.SettingSecret || vault.IsSecretEnv(setting.Env)
}

// Declared returns the settings the plugin of this kind declares.
func (p *Plugins) Declared(kind string) ([]contracts.Setting, error) {
	installed := p.installed()
	for index := range installed {
		if installed[index].Manifest.Kind == kind {
			return installed[index].Manifest.Config, nil
		}
	}
	return nil, ErrNoPlugin
}

// Token returns the first secret the plugin of this kind declares that the vault holds, and whether one is set.
func (p *Plugins) Token(ctx context.Context, kind string) (string, bool, error) {
	declared, err := p.Declared(kind)
	if err != nil {
		return "", false, err
	}
	var names []string
	for index := range declared {
		if declared[index].Env != "" && IsSecret(&declared[index]) {
			names = append(names, vault.EnvName(declared[index].Env))
		}
	}
	values, err := vault.Values(ctx, p.variables.places.Vault(), names)
	if err != nil {
		return "", false, err
	}
	for _, name := range names {
		if values[name] != "" {
			return values[name], true, nil
		}
	}
	return "", false, nil
}

// Current returns what each setting of the plugin of this kind holds. A daemon with no env file has only its secrets.
func (p *Plugins) Current(ctx context.Context, kind string) ([]Value, error) {
	declared, err := p.Declared(kind)
	if err != nil {
		return nil, err
	}
	doc, secrets, err := p.variables.held(ctx)
	if err != nil {
		return nil, err
	}
	values := make([]Value, 0, len(declared))
	for index := range declared {
		values = append(values, held(&declared[index], &doc, secrets))
	}
	return values, nil
}

// Store keeps value in the setting key of the plugin of this kind. An empty value clears the setting.
func (p *Plugins) Store(ctx context.Context, kind, key, value string) (Kept, error) {
	setting, err := p.named(kind, key)
	if err != nil {
		return Kept{}, err
	}
	if err := checkStorable(setting, value); err != nil {
		return Kept{}, err
	}
	if value == "" {
		return p.variables.Clear(ctx, setting.Env)
	}
	return p.variables.Set(ctx, setting.Env, value)
}

func (p *Plugins) named(kind, key string) (*contracts.Setting, error) {
	declared, err := p.Declared(kind)
	if err != nil {
		return nil, err
	}
	for index := range declared {
		if declared[index].Key == key {
			return &declared[index], nil
		}
	}
	return nil, ErrUndeclared
}

func checkStorable(setting *contracts.Setting, value string) error {
	if setting.Env == "" {
		return ErrNoVariable
	}
	if setting.Kind == contracts.SettingSecret && !vault.IsSecretEnv(setting.Env) {
		return ErrSecretName
	}
	return checkValue(setting, value)
}

func held(setting *contracts.Setting, doc *envfile.Document, secrets []string) Value {
	value := Value{Key: setting.Key, Secret: IsSecret(setting)}
	if setting.Env == "" {
		return value
	}
	written := doc.Value(setting.Env)
	value.Set = written != "" || (value.Secret && slices.Contains(secrets, setting.Env))
	if !value.Secret {
		value.Value = written
	}
	return value
}
