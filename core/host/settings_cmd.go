package host

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/localized"
	"github.com/Herrscherd/herrscher/core/vault"
	"github.com/Herrscherd/herrscher/core/vault/vaultcmd"
)

const (
	nsSettings           = "settings"
	verbSettingsDescribe = "describe"
	verbSettingsGet      = "get"
	verbSettingsSet      = "set"
	paramSettingsPlugin  = "plugin"
	settingKindText      = "text"
	settingPluginIndex   = 0
	settingKeyIndex      = 1
	settingValueIndex    = 2
)

var (
	errSettingsNoPlugin  = localized.NewSentinel(clitext.HostFaultSettingsNoPlugin, "no installed plugin has this kind")
	errSettingUndeclared = localized.NewSentinel(clitext.HostFaultSettingsUndeclared, "the plugin declares no setting with this key")
	errSettingNoEnv      = localized.NewSentinel(clitext.HostFaultSettingsNoEnv, "the setting names no environment variable, so the daemon has nowhere to keep its value")
	errSettingNoValue    = localized.NewSentinel(clitext.HostFaultSettingsNoValue, "give the value as the third argument: an empty string clears the setting")
	errSettingSecretName = localized.NewSentinel(clitext.HostFaultSettingSecretName, "a secret setting needs a secret variable name, such as one ending in _TOKEN: otherwise its value would sit in clear in the settings file")
)

type settingChoiceView struct {
	Value string `json:"value"`
	Label string `json:"label,omitempty"`
}

type settingView struct {
	Key      string              `json:"key"`
	Kind     string              `json:"kind"`
	Label    string              `json:"label,omitempty"`
	Group    string              `json:"group,omitempty"`
	Help     string              `json:"help,omitempty"`
	Default  string              `json:"default,omitempty"`
	Choices  []settingChoiceView `json:"choices,omitempty"`
	Required bool                `json:"required"`
	Restart  bool                `json:"restart"`
	Advanced bool                `json:"advanced"`
	Secret   bool                `json:"secret"`
}

type settingsDescription struct {
	Plugin   string        `json:"plugin"`
	Settings []settingView `json:"settings"`
}

type settingValueView struct {
	Key    string `json:"key"`
	Secret bool   `json:"secret"`
	Set    bool   `json:"set"`
	Value  string `json:"value,omitempty"`
}

type settingsValues struct {
	Plugin   string             `json:"plugin"`
	Settings []settingValueView `json:"settings"`
}

const settingsResource = contracts.Resource(nsSettings)

func settingsFamilyNode(messages *clitext.Messages, lang languageSource, path func() string, edits *editLock, plugins func() []contracts.Plugin) (contracts.FamilyNode, error) {
	var failures []error
	name := func(text string) contracts.Name { return cli.TreeName(text, &failures) }
	node := contracts.Family(
		name(nsSettings), contracts.RoleMember,
		contracts.Leaf(name(verbSettingsDescribe), contracts.EffectRead, settingsDescribeRun(plugins)).Role(contracts.RoleViewer).Sessions(contracts.SessionAll).
			ValueParam(paramSettingsPlugin, clitext.CmdParamSettingsPlugin, false),
		contracts.Leaf(name(verbSettingsGet), contracts.EffectRead, settingsGetRun(plugins, path)).Sessions(contracts.SessionNever).Stewards(contracts.SessionNever).
			ValueParam(paramSettingsPlugin, clitext.CmdParamSettingsPlugin, false),
		contracts.Leaf(name(verbSettingsSet), contracts.EffectAdmin, settingsSetRun(messages, lang, path, edits, plugins)).Role(contracts.RoleOwner).Sessions(contracts.SessionNever).Stewards(contracts.SessionNever).Access(settingsResource).
			Param(paramSettingsPlugin, clitext.CmdParamSettingsPlugin, true).
			Param(paramKey, clitext.CmdParamSettingsKey, true).
			Param(paramValue, clitext.CmdParamSettingsValue, false).Secret(),
	)
	if len(failures) > 0 {
		return contracts.FamilyNode{}, errors.Join(failures...)
	}
	return node, nil
}

func settingsDescribeRun(plugins func() []contracts.Plugin) func(context.Context, contracts.Input) (contracts.Result, error) {
	return func(_ context.Context, input contracts.Input) (contracts.Result, error) {
		plugin, err := settingsPluginNamed(plugins, settingsArg(input, paramSettingsPlugin, settingPluginIndex))
		if err != nil {
			return contracts.Result{}, err
		}
		return cli.Data(encodeSettingsJSON(describeSettings(plugin)))
	}
}

func settingsGetRun(plugins func() []contracts.Plugin, path func() string) func(context.Context, contracts.Input) (contracts.Result, error) {
	return func(ctx context.Context, input contracts.Input) (contracts.Result, error) {
		plugin, err := settingsPluginNamed(plugins, settingsArg(input, paramSettingsPlugin, settingPluginIndex))
		if err != nil {
			return contracts.Result{}, err
		}
		values, err := currentSettings(ctx, plugin, path())
		if err != nil {
			return contracts.Result{}, err
		}
		return cli.Data(encodeSettingsJSON(values))
	}
}

func settingsSetRun(messages *clitext.Messages, lang languageSource, path func() string, edits *editLock, plugins func() []contracts.Plugin) func(context.Context, contracts.Input) (contracts.Result, error) {
	return func(ctx context.Context, input contracts.Input) (contracts.Result, error) {
		plugin, err := settingsPluginNamed(plugins, settingsArg(input, paramSettingsPlugin, settingPluginIndex))
		if err != nil {
			return contracts.Result{}, err
		}
		setting, err := settingNamed(plugin, settingsArg(input, paramKey, settingKeyIndex))
		if err != nil {
			return contracts.Result{}, err
		}
		value, given := settingsValueArg(input, paramValue, settingValueIndex)
		if !given {
			return contracts.Result{}, errSettingNoValue
		}
		return cli.Data(storeSetting(ctx, messages, lang, path(), edits, setting, value))
	}
}

func storeSetting(ctx context.Context, messages *clitext.Messages, lang languageSource, file string, edits *editLock, setting *contracts.Setting, value string) (string, error) {
	if setting.Env == "" {
		return "", errSettingNoEnv
	}
	if err := checkEnvKey(setting.Env); err != nil {
		return "", err
	}
	if err := checkStoredValue(setting.Env, value); err != nil {
		return "", err
	}
	if setting.Kind == contracts.SettingSecret && !vault.IsSecretEnv(setting.Env) {
		return "", errSettingSecretName
	}
	if err := checkSettingValue(setting, value); err != nil {
		return "", err
	}
	if storedInVault(setting) {
		keeper := vaultcmd.Keeper{Messages: messages, Language: lang()}
		return keeper.Edit(ctx, value != "", func(opened *vault.Editor) (string, error) {
			if err := writeVaultSetting(opened, setting.Env, value); err != nil {
				return "", err
			}
			return keeper.Reply(clitext.HostEnvVaultSet, clitext.Params{clitext.ParamKey: setting.Env}, opened.Home())
		})
	}
	return editEnv(messages, lang, file, setting.Env, clitext.HostConfigSet, edits, func(doc *envDocument) error {
		if value == "" {
			doc.unset(setting.Env)
			return nil
		}
		return doc.set(setting.Env, value)
	})
}

func writeVaultSetting(opened *vault.Editor, env, value string) error {
	name := vault.EnvName(env)
	if value == "" {
		err := opened.Remove(name)
		if errors.Is(err, vault.ErrNotFound) {
			return nil
		}
		return err
	}
	return opened.Set(name, vault.EnvKind, value)
}

func currentSettings(ctx context.Context, plugin *contracts.Plugin, file string) (settingsValues, error) {
	var doc envDocument
	if file != "" {
		read, err := readEnvDocument(file)
		if err != nil {
			return settingsValues{}, err
		}
		doc = read
	}
	secrets, err := vault.EnvNames(ctx, vault.DefaultDir())
	if err != nil {
		return settingsValues{}, err
	}
	values := settingsValues{Plugin: plugin.Manifest.Kind, Settings: make([]settingValueView, 0, len(plugin.Manifest.Config))}
	for index := range plugin.Manifest.Config {
		values.Settings = append(values.Settings, currentSetting(&plugin.Manifest.Config[index], doc, secrets))
	}
	return values, nil
}

func currentSetting(setting *contracts.Setting, doc envDocument, secrets []string) settingValueView {
	view := settingValueView{Key: setting.Key, Secret: isSecretSetting(setting)}
	if setting.Env == "" {
		return view
	}
	found := doc.index(setting.Env)
	inFile := found >= 0 && doc.lines[found].value != ""
	if view.Secret {
		view.Set = inFile || slices.Contains(secrets, setting.Env)
		return view
	}
	if inFile {
		view.Set = true
		view.Value = doc.lines[found].value
	}
	return view
}

func describeSettings(plugin *contracts.Plugin) settingsDescription {
	description := settingsDescription{Plugin: plugin.Manifest.Kind, Settings: make([]settingView, 0, len(plugin.Manifest.Config))}
	for index := range plugin.Manifest.Config {
		description.Settings = append(description.Settings, describeSetting(&plugin.Manifest.Config[index]))
	}
	return description
}

func describeSetting(setting *contracts.Setting) settingView {
	view := settingView{
		Key:      setting.Key,
		Kind:     kindName(setting.Kind),
		Label:    setting.Label,
		Group:    setting.Group,
		Help:     setting.Help,
		Required: setting.Required,
		Restart:  setting.Restart,
		Advanced: setting.Advanced,
		Secret:   isSecretSetting(setting),
	}
	if !view.Secret {
		view.Default = setting.Default
	}
	for _, choice := range setting.Choices {
		view.Choices = append(view.Choices, settingChoiceView{Value: choice.Value, Label: choice.Label})
	}
	return view
}

func kindName(kind contracts.SettingKind) string {
	if kind == contracts.SettingText {
		return settingKindText
	}
	return string(kind)
}

func storedInVault(setting *contracts.Setting) bool {
	return vault.IsSecretEnv(setting.Env)
}

func isSecretSetting(setting *contracts.Setting) bool {
	return setting.Kind == contracts.SettingSecret || vault.IsSecretEnv(setting.Env)
}

func settingsPluginNamed(plugins func() []contracts.Plugin, kind string) (*contracts.Plugin, error) {
	declared := plugins()
	for index := range declared {
		if declared[index].Manifest.Kind == kind {
			return &declared[index], nil
		}
	}
	return nil, errSettingsNoPlugin
}

func settingNamed(plugin *contracts.Plugin, key string) (*contracts.Setting, error) {
	for index := range plugin.Manifest.Config {
		if plugin.Manifest.Config[index].Key == key {
			return &plugin.Manifest.Config[index], nil
		}
	}
	return nil, errSettingUndeclared
}

func settingsArg(input contracts.Input, name string, index int) string {
	value, given := settingsValueArg(input, name, index)
	if !given {
		return ""
	}
	return strings.TrimSpace(value)
}

func settingsValueArg(input contracts.Input, name string, index int) (string, bool) {
	if value, given := input.Lookup(name); given {
		return value, true
	}
	if index < len(input.Rest) {
		return input.Rest[index], true
	}
	return "", false
}

func encodeSettingsJSON(value any) (string, error) {
	raw, err := json.Marshal(value)
	if err != nil {
		return "", err
	}
	return string(raw), nil
}
