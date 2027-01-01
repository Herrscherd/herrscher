package settingscmd

import (
	"context"
	"encoding/json"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/settings"
	"github.com/Herrscherd/herrscher/core/localized"
)

const (
	familySettings   = "settings"
	verbDescribe     = "describe"
	paramPlugin      = "plugin"
	kindText         = "text"
	pluginIndex      = 0
	keyIndex         = 1
	valueIndex       = 2
	settingsResource = contracts.Resource(familySettings)
)

var errNoValue = localized.NewSentinel(clitext.HostFaultSettingsNoValue, "give the value as the third argument: an empty string clears the setting")

type choiceView struct {
	Value string `json:"value"`
	Label string `json:"label,omitempty"`
}

type settingView struct {
	Key      string       `json:"key"`
	Kind     string       `json:"kind"`
	Label    string       `json:"label,omitempty"`
	Group    string       `json:"group,omitempty"`
	Help     string       `json:"help,omitempty"`
	Default  string       `json:"default,omitempty"`
	Choices  []choiceView `json:"choices,omitempty"`
	Required bool         `json:"required"`
	Restart  bool         `json:"restart"`
	Advanced bool         `json:"advanced"`
	Secret   bool         `json:"secret"`
}

type descriptionView struct {
	Plugin   string        `json:"plugin"`
	Settings []settingView `json:"settings"`
}

type valueView struct {
	Key    string `json:"key"`
	Secret bool   `json:"secret"`
	Set    bool   `json:"set"`
	Value  string `json:"value,omitempty"`
}

type valuesView struct {
	Plugin   string      `json:"plugin"`
	Settings []valueView `json:"settings"`
}

func (c commands) settingsFamily(name func(string) command.Name) command.FamilyNode {
	return command.Family(
		name(familySettings), contracts.RoleMember,
		command.Leaf(name(verbDescribe), contracts.EffectRead, c.settingsDescribe).Role(contracts.RoleViewer).Sessions(command.SessionAll).
			ValueParam(paramPlugin, clitext.CmdParamSettingsPlugin, false),
		command.Leaf(name(verbGet), contracts.EffectRead, c.settingsGet).Sessions(command.SessionNever).Stewards(command.SessionNever).
			ValueParam(paramPlugin, clitext.CmdParamSettingsPlugin, false),
		command.Leaf(name(verbSet), contracts.EffectAdmin, c.settingsSet).Role(contracts.RoleOwner).Sessions(command.SessionNever).Stewards(command.SessionNever).Access(settingsResource).
			Param(paramPlugin, clitext.CmdParamSettingsPlugin, true).
			Param(paramKey, clitext.CmdParamSettingsKey, true).
			Param(paramValue, clitext.CmdParamSettingsValue, false).Secret(),
	)
}

func (c commands) settingsDescribe(_ context.Context, input command.Input) (contracts.Result, error) {
	plugin := namedOrPlaced(input, paramPlugin, pluginIndex)
	declared, err := c.Plugins.Declared(plugin)
	if err != nil {
		return contracts.Result{}, err
	}
	view := descriptionView{Plugin: plugin, Settings: make([]settingView, 0, len(declared))}
	for index := range declared {
		view.Settings = append(view.Settings, viewOf(&declared[index]))
	}
	return encoded(view)
}

func (c commands) settingsGet(ctx context.Context, input command.Input) (contracts.Result, error) {
	plugin := namedOrPlaced(input, paramPlugin, pluginIndex)
	values, err := c.Plugins.Current(ctx, plugin)
	if err != nil {
		return contracts.Result{}, err
	}
	view := valuesView{Plugin: plugin, Settings: make([]valueView, 0, len(values))}
	for _, value := range values {
		view.Settings = append(view.Settings, valueView(value))
	}
	return encoded(view)
}

func (c commands) settingsSet(ctx context.Context, input command.Input) (contracts.Result, error) {
	value, given := rawArgument(input, paramValue, valueIndex)
	if !given {
		return contracts.Result{}, errNoValue
	}
	kept, err := c.Plugins.Store(ctx, namedOrPlaced(input, paramPlugin, pluginIndex), namedOrPlaced(input, paramKey, keyIndex), value)
	if err != nil {
		return contracts.Result{}, c.Vault(c.Language()).Failure(err)
	}
	return cli.Data(c.keptIn(kept, clitext.HostConfigSet, clitext.HostEnvVaultSet))
}

func viewOf(setting *contracts.Setting) settingView {
	view := settingView{
		Key:      setting.Key,
		Kind:     kindName(setting.Kind),
		Label:    setting.Label,
		Group:    setting.Group,
		Help:     setting.Help,
		Required: setting.Required,
		Restart:  setting.Restart,
		Advanced: setting.Advanced,
		Secret:   settings.IsSecret(setting),
	}
	if !view.Secret {
		view.Default = setting.Default
	}
	for _, choice := range setting.Choices {
		view.Choices = append(view.Choices, choiceView{Value: choice.Value, Label: choice.Label})
	}
	return view
}

func kindName(kind contracts.SettingKind) string {
	if kind == contracts.SettingText {
		return kindText
	}
	return string(kind)
}

func namedOrPlaced(input command.Input, name string, index int) string {
	value, _ := rawArgument(input, name, index)
	return strings.TrimSpace(value)
}

func rawArgument(input command.Input, name string, index int) (string, bool) {
	if value, given := input.Lookup(name); given {
		return value, true
	}
	if index < len(input.Rest) {
		return input.Rest[index], true
	}
	return "", false
}

func encoded(view any) (contracts.Result, error) {
	raw, err := json.Marshal(view)
	if err != nil {
		return contracts.Result{}, err
	}
	return contracts.DataResult(string(raw)), nil
}
