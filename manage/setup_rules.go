package manage

import (
	"cmp"
	"slices"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/backend"
	"github.com/Herrscherd/herrscher-contracts/plugin"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/vault"
)

type settingValue func(env string) string

type fieldValue func(field *plugin.SetupField) string

func modeTexts(mode *plugin.SetupMode) (clitext.Key, clitext.Key) {
	label, hint := clitext.ExternalKey(mode.Label), clitext.ExternalKey(mode.Hint)
	if mode.Form == backend.LoginKey && label == "" {
		return clitext.SetupAPIKey, cmp.Or(hint, clitext.SetupAPIKeyHint)
	}
	return label, hint
}

func fieldLabel(mode *plugin.SetupMode, field *plugin.SetupField) clitext.Key {
	label := clitext.ExternalKey(field.Label)
	if mode.Form == backend.LoginKey && label == "" {
		return clitext.SetupAPIKey
	}
	return label
}

func appliedSetting(path bool, raw string) string {
	if path {
		return expandHome(raw)
	}
	return raw
}

func (mod *setupModule) pathSetting(env string) bool {
	return slices.ContainsFunc(mod.fields(), func(field plugin.SetupField) bool {
		return field.Env == env && field.Path
	})
}

func (mod *setupModule) pluginConfig(raw settingValue) contracts.PluginConfig {
	config := contracts.PluginConfig{Settings: make(map[string]string)}
	for index := range mod.plugin.Manifest.Config {
		setting := &mod.plugin.Manifest.Config[index]
		config.Settings[setting.Key] = setting.Default
		if setting.Env == "" {
			continue
		}
		if value := appliedSetting(mod.pathSetting(setting.Env), raw(setting.Env)); value != "" {
			config.Settings[setting.Key] = value
		}
	}
	return config
}

func (mod *setupModule) refusalOf(raw settingValue) *plugin.SetupMessage {
	validate := mod.screen().Validate
	if validate == nil {
		return nil
	}
	return validate(mod.pluginConfig(raw))
}

func missingRequired(mode *plugin.SetupMode, value fieldValue) bool {
	return slices.ContainsFunc(mode.Fields, func(field plugin.SetupField) bool {
		return field.Required && value(&field) == ""
	})
}

func summaryOf(mode *plugin.SetupMode, value fieldValue) string {
	for index := range mode.Fields {
		field := &mode.Fields[index]
		if field.Summary {
			return cmp.Or(value(field), field.Placeholder)
		}
	}
	return ""
}

func modeConfigured(mode *plugin.SetupMode, value fieldValue) bool {
	return summaryOf(mode, value) != "" || !missingRequired(mode, value)
}

func screenValues(getenv func(string) string) fieldValue {
	return func(field *plugin.SetupField) string {
		if field.Env == "" {
			return ""
		}
		return getenv(field.Env)
	}
}

func exposedValue(env string, secret bool, value string) string {
	if secret || (env != "" && vault.IsSecretEnv(env)) {
		return ""
	}
	return value
}
