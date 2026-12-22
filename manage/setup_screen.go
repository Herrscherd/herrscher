package manage

import (
	"cmp"
	"context"
	"encoding/json"
	"os"
	"slices"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/envx"
	"github.com/Herrscherd/herrscher/core/localized"
	"github.com/Herrscherd/herrscher/internal/errwriter"
)

const setupScreenVerb = "screen"

var errScreenUsage = localized.CauseError("setup screen takes one plugin name")

type screenReport struct {
	Kind       string       `json:"kind"`
	Declared   bool         `json:"declared"`
	Title      string       `json:"title,omitempty"`
	Intro      string       `json:"intro,omitempty"`
	Configured bool         `json:"configured"`
	Selected   int          `json:"selected"`
	Modes      []screenMode `json:"modes"`
}

type screenMode struct {
	Form   contracts.LoginForm `json:"form"`
	Label  string              `json:"label"`
	Hint   string              `json:"hint,omitempty"`
	Action string              `json:"action,omitempty"`
	Check  bool                `json:"check"`
	Login  []string            `json:"login,omitempty"`
	Fields []screenField       `json:"fields"`
}

type screenField struct {
	Key         string `json:"key"`
	Env         string `json:"env,omitempty"`
	Label       string `json:"label"`
	Hint        string `json:"hint,omitempty"`
	Placeholder string `json:"placeholder,omitempty"`
	Secret      bool   `json:"secret"`
	Path        bool   `json:"path"`
	Required    bool   `json:"required"`
	Summary     bool   `json:"summary"`
	Set         bool   `json:"set"`
	Value       string `json:"value,omitempty"`
}

func setupScreenCmd(ctx context.Context, messages *clitext.Messages, args []string) int {
	out, errOut := errwriter.New(os.Stdout), errwriter.New(os.Stderr)
	if len(args) != 1 || strings.HasPrefix(args[0], "-") {
		errOut.Println(failure(messages, errScreenUsage, clitext.SetupScreenUsage, nil))
		return errwriter.Finish(exitUsage, out, errOut)
	}
	report, found, err := screenReportOf(ctx, messages, args[0], envx.Getenv)
	if err != nil {
		errOut.Println(err)
		return errwriter.Finish(1, out, errOut)
	}
	if !found {
		errOut.Println(failure(messages, errUnknownPlugin, clitext.SetupScreenUnknown, clitext.Params{clitext.ParamName: args[0]}))
		return errwriter.Finish(exitUsage, out, errOut)
	}
	raw, err := json.Marshal(report)
	if err != nil {
		errOut.Println(err)
		return errwriter.Finish(1, out, errOut)
	}
	out.Println(string(raw))
	return errwriter.Finish(0, out, errOut)
}

func screenPlugin(kind string) (*contracts.Plugin, bool) {
	plugins := contracts.Default.Plugins()
	index := slices.IndexFunc(plugins, func(plugin contracts.Plugin) bool { return plugin.Manifest.Kind == kind })
	if index < 0 {
		return nil, false
	}
	return &plugins[index], true
}

func screenOf(messages *clitext.Messages, plugin *contracts.Plugin, getenv func(string) string) screenReport {
	report := screenReport{Kind: plugin.Manifest.Kind, Modes: []screenMode{}}
	if plugin.Setup == nil || plugin.Setup.Screen == nil {
		return report
	}
	mod := &setupModule{Kind: plugin.Manifest.Kind, plugin: plugin}
	screen := mod.screen()
	settings := screenSettings(mod, getenv)
	report.Declared = true
	report.Title = screenText(messages, clitext.ExternalKey(screen.Title))
	report.Intro = screenText(messages, clitext.ExternalKey(screen.Intro))
	for index := range screen.Modes {
		report.Modes = append(report.Modes, screenModeOf(messages, mod, &screen.Modes[index], settings))
	}
	if len(report.Modes) == 0 {
		return report
	}
	report.Selected = max(slices.IndexFunc(screen.Modes, func(mode contracts.SetupMode) bool { return modeSaved(&mode, settings) }), 0)
	report.Configured = !screenLacksRequired(report.Modes[report.Selected]) && screenAccepted(mod, getenv)
	return report
}

func screenSettings(mod *setupModule, getenv func(string) string) map[string]string {
	settings := make(map[string]string)
	for _, field := range mod.fields() {
		if value := getenv(field.Env); field.Env != "" && value != "" {
			settings[field.Env] = value
		}
	}
	return settings
}

func screenModeOf(messages *clitext.Messages, mod *setupModule, mode *contracts.SetupMode, settings map[string]string) screenMode {
	label, hint := clitext.ExternalKey(mode.Label), clitext.ExternalKey(mode.Hint)
	if mode.Form == contracts.LoginKey && label == "" {
		label, hint = clitext.SetupAPIKey, cmp.Or(hint, clitext.SetupAPIKeyHint)
	}
	out := screenMode{
		Form:   mode.Form,
		Label:  screenText(messages, label),
		Hint:   screenText(messages, hint),
		Action: screenText(messages, clitext.ExternalKey(mode.Action)),
		Check:  mode.Check.Run != nil,
		Fields: []screenField{},
	}
	if mode.SignsIn() {
		out.Login = mod.loginCommand()
	}
	for index := range mode.Fields {
		out.Fields = append(out.Fields, screenFieldOf(messages, &mode.Fields[index], settings))
	}
	return out
}

func screenFieldOf(messages *clitext.Messages, field *contracts.SetupField, settings map[string]string) screenField {
	out := screenField{
		Key:         field.Key,
		Env:         field.Env,
		Label:       screenText(messages, clitext.ExternalKey(field.Label)),
		Hint:        screenText(messages, clitext.ExternalKey(field.Hint)),
		Placeholder: field.Placeholder,
		Secret:      field.Secret,
		Path:        field.Path,
		Required:    field.Required,
		Summary:     field.Summary,
		Set:         field.Env != "" && settings[field.Env] != "",
	}
	if !field.Secret && out.Set {
		out.Value = settings[field.Env]
	}
	return out
}

func screenLacksRequired(mode screenMode) bool {
	return slices.ContainsFunc(mode.Fields, func(field screenField) bool { return field.Required && !field.Set })
}

func screenAccepted(mod *setupModule, getenv func(string) string) bool {
	validate := mod.screen().Validate
	if validate == nil {
		return true
	}
	config := contracts.PluginConfig{Settings: make(map[string]string)}
	for index := range mod.plugin.Manifest.Config {
		setting := &mod.plugin.Manifest.Config[index]
		config.Settings[setting.Key] = setting.Default
		if value := getenv(setting.Env); setting.Env != "" && value != "" {
			config.Settings[setting.Key] = value
		}
	}
	return validate(config) == nil
}

func screenText(messages *clitext.Messages, key clitext.Key) string {
	if key == "" {
		return ""
	}
	return msg(messages, key, nil)
}
