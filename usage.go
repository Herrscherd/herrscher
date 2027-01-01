package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"

	"github.com/charmbracelet/lipgloss"

	"github.com/Herrscherd/herrscher-contracts/connector"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher-contracts/plugin"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/platformtext"
)

const (
	usageColumn         = 38
	usageShownOperation = 4
)

func usage(messages *clitext.Messages, lang i18n.Language) error {
	return writeTopUsage(os.Stderr, messages, lang)
}

func writeTopUsage(out io.Writer, messages *clitext.Messages, lang i18n.Language) error {
	renderer := lipgloss.NewRenderer(out)
	var (
		banner  = renderer.NewStyle().Bold(true).Foreground(lipgloss.Color("13"))
		tagline = renderer.NewStyle().Faint(true)
		section = renderer.NewStyle().Bold(true).Foreground(lipgloss.Color("14"))
		verb    = renderer.NewStyle().Bold(true)
		hint    = renderer.NewStyle().Faint(true)
	)
	translator := messages.For(lang)
	platform := platformtext.For(lang)

	row := func(value string, help clitext.Key, params ...clitext.Params) string {
		pad := usageColumn - len([]rune(value))
		if pad < 1 {
			pad = 1
		}
		var values clitext.Params
		if len(params) > 0 {
			values = params[0]
		}
		return "    " + verb.Render(value) + strings.Repeat(" ", pad) + hint.Render(translator.Text(help, values))
	}

	group := func(title clitext.Key, rows ...string) string {
		return "  " + section.Render(translator.Text(title, nil)) + "\n" + strings.Join(rows, "\n")
	}

	head := []string{
		"  " + banner.Render("⛧ HERRSCHER"),
		"  " + tagline.Render(platform.Text(platformtext.UsageTagline)),
		"",
		group(
			clitext.UsageGroupStart,
			row("herrscher \"<texte>\"", clitext.UsageStartTask),
			row("herrscher --print \"<texte>\"", clitext.UsageStartPrint),
			row("herrscher", clitext.UsageStartStatus),
			row("herrscher version", clitext.UsageStartVersion),
			row("herrscher setup run", clitext.UsageStartSetup),
		),
		"",
		group(
			clitext.UsageGroupSessions,
			row("session  <create|close|list|who>", clitext.UsageSessionVerbs),
			row("attach   <session>", clitext.UsageAttach),
			row("agent    <create|list|show|set-soul|set-reply>", clitext.UsageAgentVerbs),
			row("bot      <list|set|token>", clitext.UsageBotVerbs),
			row("soul     <shared|set-shared>", clitext.UsageSoulVerbs),
			row("person   <add|link|list>", clitext.UsagePersonVerbs),
			row("project  <create|list|show|…>", clitext.UsageProjectVerbs),
			row("schedule <add|list|run|…>", clitext.UsageScheduleVerbs),
			row("queue    <list|drop|edit>", clitext.UsageQueueVerbs),
			row("notice   <list|routes|route>", clitext.UsageNoticeVerbs),
			row("gateway  <list|defaults>", clitext.UsageGatewayVerbs),
			row("worktree <list|branches|attach|prune-merged>", clitext.UsageWorktreeVerbs),
			row("forge    <issues|pulls>", clitext.UsageForgeVerbs),
			row("skill    list", clitext.UsageSkillVerbs),
			row("memory   <locate|forget|record>", clitext.UsageMemoryVerbs),
			row("models   list", clitext.UsageModelsVerbs),
		),
		"",
		group(
			clitext.UsageGroupAccess,
			row("host       <add|list|check|provision|rm>", clitext.UsageHostVerbs),
			row("connection <add|list|remove|…>", clitext.UsageConnectionVerbs),
			row("org        <create|invite|join|members|leave|usage>", clitext.UsageOrgVerbs),
			row("device     <pair|list|revoke|…>", clitext.UsageDeviceVerbs),
			row("role       <list|show|grant|revoke>", clitext.UsageRoleVerbs),
			row("approve    <list|allow|deny|rule|mode>", clitext.UsageApproveVerbs),
			row("account    <list|add|remove|default|label>", clitext.UsageAccountVerbs),
		),
		"",
		group(
			clitext.UsageGroupSettings,
			row("env    <get|set|unset|request>", clitext.UsageEnvVerbs),
			row("config <get|set|unset>", clitext.UsageConfigVerbs),
			row("settings <describe|get|set>", clitext.UsageSettingsVerbs),
			row("ui     <contributions|catalog|prefs>", clitext.UsageUIVerbs),
			row("set    <home|lang|source>", clitext.UsageSetVerbs),
			row("vault  <list|set|rm|rotate|export>", clitext.UsageVaultVerbs),
			row("mcp    <add|list|connect|…>", clitext.UsageMCPVerbs),
		),
		"",
		group(
			clitext.UsageGroupDaemon,
			row("serve", clitext.UsageServe),
			row("bridge  --cmd '<command>'", clitext.UsageBridge),
			row("service <"+clitext.Pipes(serviceSubcommands())+">", clitext.UsageService),
			row("proxy   <command|events>", clitext.UsageProxy),
		),
		"",
		group(
			clitext.UsageGroupDiagnostics,
			row("commands", clitext.UsageCommands),
			row("health", clitext.UsageHealth),
			row("routes", clitext.UsageRoutes),
			row("whoami", clitext.UsageWhoami),
			row("usage", clitext.UsageUsage, clitext.Params{clitext.ParamViews: clitext.Enumeration(usageViews())}),
		),
		"",
	}
	plugins := pluginFamilyRows(row)
	if len(plugins) > 0 {
		head = append(head, group(clitext.UsageGroupPlugins, plugins...), "")
	}
	tail := []string{
		group(
			clitext.UsageGroupSetup,
			row("setup   <run|check|screen>", clitext.UsageSetupVerbs),
			row("connect <login|logout|status>", clitext.UsageConnectVerbs),
			row("plugin  <list|add|remove|rm|pin|unpin>", clitext.UsagePluginVerbs),
			row("update", clitext.UsageUpdate),
			row("install", clitext.UsageInstall),
		),
		"",
		"  " + hint.Render(translator.Text(clitext.UsageHelpFooter, nil)),
		"",
		"  " + hint.Render(platform.Text(platformtext.UsageEnvPlugins)),
		"  " + hint.Render(translator.Text(clitext.UsageEnvOwner, nil)),
		"  " + hint.Render(translator.Text(clitext.UsageEnvRoute, nil)),
		"  " + hint.Render(translator.Text(clitext.UsageEnvGateway, nil)),
		"  " + hint.Render(translator.Text(clitext.UsageEnvDefaultModel, nil)),
		"  " + hint.Render(translator.Text(clitext.UsageEnvSetupRoute, nil)),
	}
	if err := errors.Join(translator.Err(), platform.Err()); err != nil {
		return messages.CausedFailure(lang, err, clitext.UsageWrap, nil)
	}

	_, err := fmt.Fprintln(out, strings.Join(slices.Concat(head, tail), "\n"))
	return err
}

func pluginFamilyRows(row func(string, clitext.Key, ...clitext.Params) string) []string {
	plugins := plugin.Default.Connectors()
	connectors := make([]*connector.Connector, 0, len(plugins))
	for index := range plugins {
		connectors = append(connectors, plugins[index].Connector)
	}
	slices.SortFunc(connectors, func(a, b *connector.Connector) int { return strings.Compare(a.Family(), b.Family()) })
	rows := make([]string, 0, len(connectors))
	for _, conn := range connectors {
		rows = append(rows, row(pluginCommandSummary(conn), clitext.UsageConnectorFamily))
	}
	return rows
}

func pluginCommandSummary(conn *connector.Connector) string {
	operations := conn.Operations()
	if len(operations) == 0 {
		return conn.Family()
	}
	names := []string{}
	for index, operation := range operations {
		if index == usageShownOperation {
			names = append(names, "…")
			break
		}
		names = append(names, operation.Name)
	}
	return conn.Family() + " <" + clitext.Pipes(names) + ">"
}
