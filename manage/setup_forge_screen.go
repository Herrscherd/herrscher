package manage

import (
	"context"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/forgeport"
	"github.com/Herrscherd/herrscher/core/host"
)

func forgeSignIn(kind string) (host.SignInConnections, bool) {
	if kind != forgeport.Family() {
		return host.SignInConnections{}, false
	}
	sign, err := host.TerminalSignIn(kind)
	return sign, err == nil
}

func forgeTitle(sign host.SignInConnections) string {
	if declared := forgeport.Declaration(); declared != nil && declared.Name != "" {
		return declared.Name
	}
	return sign.Family()
}

func forgeScreenOf(messages *clitext.Messages, sign host.SignInConnections, connected bool) screenReport {
	mode := screenMode{
		Form:   contracts.LoginDevice,
		Label:  screenText(messages, clitext.ExternalKey(sign.HelpKey())),
		Login:  sign.LoginCommand(),
		Fields: []screenField{},
	}
	forgeHost, hostErr := sign.DefaultHost()
	for _, setting := range sign.Settings() {
		field := screenField{
			Key:      setting.Key,
			Label:    screenText(messages, clitext.ExternalKey(setting.Help)),
			Required: setting.Required,
		}
		if setting.Key == sign.HostSetting() && hostErr == nil {
			field.Set = true
			field.Value = forgeHost.String()
		}
		mode.Fields = append(mode.Fields, field)
	}
	return screenReport{
		Kind:       sign.Family(),
		Declared:   true,
		Title:      forgeTitle(sign),
		Configured: connected && !screenLacksRequired(mode),
		Modes:      []screenMode{mode},
	}
}

func screenReportOf(ctx context.Context, messages *clitext.Messages, kind string, getenv func(string) string) (screenReport, bool, error) {
	plugin, found := screenPlugin(kind)
	if found && plugin.Setup != nil && plugin.Setup.Screen != nil {
		return screenOf(messages, plugin, getenv), true, nil
	}
	if sign, isForge := forgeSignIn(kind); isForge {
		connected, err := sign.Connected(ctx)
		if err != nil {
			return screenReport{}, true, err
		}
		return forgeScreenOf(messages, sign, connected), true, nil
	}
	if found {
		return screenOf(messages, plugin, getenv), true, nil
	}
	return screenReport{}, false, nil
}
