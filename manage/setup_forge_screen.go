package manage

import (
	"context"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/backend"
	"github.com/Herrscherd/herrscher-contracts/plugin"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/connectors"
	"github.com/Herrscherd/herrscher/core/connectors/connectorcmd"
	"github.com/Herrscherd/herrscher/core/forgeport"
	"github.com/Herrscherd/herrscher/core/operatorterminal"
)

func forgeSignIn(messages *clitext.Messages, kind string) (connectors.ForgeSignIn, bool) {
	if kind != forgeport.Family() {
		return connectors.ForgeSignIn{}, false
	}
	sign, err := connectors.ForgeSignInOf(operatorterminal.SignIns(messages), kind)
	return sign, err == nil
}

func forgeTitle(sign connectors.ForgeSignIn) string {
	if declared := forgeport.Declaration(); declared != nil && declared.Name != "" {
		return declared.Name
	}
	return sign.Family()
}

func forgeScreenOf(messages *clitext.Messages, sign connectors.ForgeSignIn, forgeHost contracts.ForgeHost, connected bool) screenReport {
	mode := plugin.SetupMode{Form: backend.LoginDevice}
	screen := screenMode{
		Form:   backend.LoginDevice,
		Label:  screenText(messages, clitext.ExternalKey(sign.HelpKey())),
		Login:  []string{sign.Family(), connectorcmd.VerbAdd},
		Fields: []screenField{},
	}
	for _, setting := range sign.Settings() {
		field := plugin.SetupField{Key: setting.Key, Label: setting.Help, Required: setting.Required}
		value := ""
		if setting.Key == sign.HostSetting() {
			value = forgeHost.String()
		}
		screen.Fields = append(screen.Fields, screenFieldOf(messages, &mode, &field, value))
	}
	return screenReport{
		Kind:       sign.Family(),
		Declared:   true,
		Title:      forgeTitle(sign),
		Configured: connected,
		Modes:      []screenMode{screen},
	}
}

func screenReportOf(ctx context.Context, messages *clitext.Messages, kind string, getenv func(string) string) (screenReport, bool, error) {
	declaration, found := screenPlugin(kind)
	if found && declaration.Setup != nil && declaration.Setup.Screen != nil {
		return screenOf(messages, declaration, getenv), true, nil
	}
	if sign, isForge := forgeSignIn(messages, kind); isForge {
		forgeHost, err := sign.DefaultHost()
		if err != nil {
			return screenReport{}, true, err
		}
		account, err := sign.Account(ctx, forgeHost)
		if err != nil {
			return screenReport{}, true, err
		}
		return forgeScreenOf(messages, sign, forgeHost, account.Connected), true, nil
	}
	if found {
		return screenOf(messages, declaration, getenv), true, nil
	}
	return screenReport{}, false, nil
}
