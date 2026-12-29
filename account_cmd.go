package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"os"
	"strings"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/backend"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/plugin"
	"github.com/Herrscherd/herrscher/core/accountlist"
	"github.com/Herrscherd/herrscher/core/accounts"
	"github.com/Herrscherd/herrscher/core/accounts/accountcmd"
	"github.com/Herrscherd/herrscher/core/agentlaunch"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/daemonproxy"
	"github.com/Herrscherd/herrscher/core/declaration"
	"github.com/Herrscherd/herrscher/core/host"
	"github.com/Herrscherd/herrscher/core/modelcatalog/modelcmd"
	"github.com/Herrscherd/herrscher/core/operatorterminal"
	"github.com/Herrscherd/herrscher/core/terminalcmd"
)

func rootTerminalRuns(layout host.RuntimeLayout, messages *clitext.Messages) terminalcmd.Runs {
	runs := terminalcmd.Runs{
		terminalcmd.Key("account", "list"): accountListRun(
			func(ctx context.Context) (contracts.Result, error) {
				return operatorterminal.AccountNeeds(messages, clitext.ClientLanguage, nil).List(ctx)
			},
			daemonAccountList(func(ctx context.Context, argv []string) (string, bool, error) {
				return forwardWithin(ctx, accountListDaemonWait, layout, argv)
			}),
		),
		terminalcmd.Key("account", "add"):                               accountAddRun(layout, messages),
		terminalcmd.Key("account", "remove"):                            accountRemoveRun(messages),
		terminalcmd.Key("account", "default"):                           accountDefaultRun(messages),
		terminalcmd.Key("account", "label"):                             accountLabelRun(messages),
		terminalcmd.Key(connectVerb, connectSubStatus):                  connectTerminalRun(messages, connectVerb, connectSubStatus),
		terminalcmd.Key(connectVerb, connectSubLogin):                   connectTerminalRun(messages, connectVerb, connectSubLogin),
		terminalcmd.Key(connectVerb, connectSubLogout):                  connectTerminalRun(messages, connectVerb, connectSubLogout),
		terminalcmd.Key(daemonproxy.Verb, daemonproxy.Command.String()): proxyTerminalRun(layout, messages, daemonproxy.Command),
		terminalcmd.Key(daemonproxy.Verb, daemonproxy.Events.String()):  proxyTerminalRun(layout, messages, daemonproxy.Events),
	}
	maps.Copy(runs, manageTerminalRuns(messages))
	return runs
}

const accountListDaemonWait = 5 * time.Second

type accountListSource func(ctx context.Context) (accountlist.List, bool)

func accountListRun(local func(ctx context.Context) (contracts.Result, error), daemon accountListSource) terminalcmd.Run {
	return func(ctx context.Context, _ command.Input) (contracts.Result, error) {
		if listed, ok := daemon(ctx); ok {
			return contracts.DataResult(listed), nil
		}
		return local(ctx)
	}
}

func daemonAccountList(forward func(ctx context.Context, argv []string) (string, bool, error)) accountListSource {
	return func(ctx context.Context) (accountlist.List, bool) {
		out, handled, err := forward(ctx, []string{"account", "list", "--json"})
		if !handled || err != nil {
			return nil, false
		}
		listed, perr := accountlist.Parse([]byte(out))
		return listed, perr == nil
	}
}

func accountAddRun(layout host.RuntimeLayout, messages *clitext.Messages) terminalcmd.Run {
	return func(ctx context.Context, input command.Input) (contracts.Result, error) {
		return contracts.Result{}, accountStoreRun(messages, func(store accounts.Store) error {
			vendor, name, err := accountArgs(messages, input.Rest)
			if err != nil {
				return err
			}
			if remote := input.Get(terminalcmd.AccountHostParam); remote != "" {
				return addAccountOn(ctx, layout, messages, remote, vendor, name)
			}
			return addAccount(ctx, messages, store, vendor, name, modelReload(messages), os.Stdin, os.Stdout)
		})
	}
}

func accountRemoveRun(messages *clitext.Messages) terminalcmd.Run {
	return func(ctx context.Context, input command.Input) (contracts.Result, error) {
		vendor, name, err := accountArgs(messages, input.Rest)
		if err != nil {
			return contracts.Result{}, err
		}
		return contracts.Result{}, removeAccount(ctx, messages, operatorterminal.AccountNeeds(messages, clitext.ClientLanguage, nil), vendor, name, os.Stdin, os.Stdout)
	}
}

func accountDefaultRun(messages *clitext.Messages) terminalcmd.Run {
	return func(ctx context.Context, input command.Input) (contracts.Result, error) {
		vendor, name, err := accountArgs(messages, input.Rest)
		if err != nil {
			return contracts.Result{}, err
		}
		text, err := operatorterminal.AccountNeeds(messages, clitext.ClientLanguage, nil).Default(ctx, vendor, name)
		if err != nil {
			return contracts.Result{}, err
		}
		return contracts.Result{}, emitf(os.Stdout, "%s\n", text)
	}
}

func accountLabelRun(messages *clitext.Messages) terminalcmd.Run {
	return func(ctx context.Context, input command.Input) (contracts.Result, error) {
		text, err := operatorterminal.AccountNeeds(messages, clitext.ClientLanguage, nil).LabelRest(ctx, input.Rest)
		if err != nil {
			return contracts.Result{}, err
		}
		return contracts.Result{}, emitf(os.Stdout, "%s\n", text)
	}
}

func accountStoreRun(messages *clitext.Messages, run func(accounts.Store) error) error {
	home, err := os.UserHomeDir()
	if err != nil {
		return messages.CausedFailure(clitext.ClientLanguage(), err, clitext.AccountResolveHome, clitext.Params{})
	}
	return run(accounts.Store{Root: accounts.DefaultRoot(home)})
}

func accountArgs(messages *clitext.Messages, args []string) (string, contracts.ProfileName, error) {
	return accountcmd.Target(messages, clitext.ClientLanguage(), args)
}

func emitf(output io.Writer, format string, values ...any) error {
	_, err := fmt.Fprintf(output, format, values...)
	return err
}

func writeText(output io.Writer, translator *clitext.Translator, key clitext.Key, params clitext.Params) error {
	text := translator.Text(key, clitext.Printable(params))
	if err := translator.Err(); err != nil {
		return err
	}
	return emitf(output, "%s\n", text)
}

func addAccountOn(ctx context.Context, layout host.RuntimeLayout, messages *clitext.Messages, remote, vendor string, name contracts.ProfileName) error {
	login, err := operatorterminal.LoginOn(ctx, layout, messages, remote, vendor, name)
	if err != nil {
		return err
	}
	login.Stdin, login.Stdout, login.Stderr = os.Stdin, os.Stdout, os.Stderr
	if runErr := login.Run(); runErr != nil {
		return messages.CausedFailure(clitext.ClientLanguage(), runErr, clitext.AccountHostLoginFailed, clitext.Params{
			clitext.ParamVendor: vendor,
			clitext.ParamName:   string(name),
			clitext.ParamHost:   remote,
		})
	}
	return nil
}

func addAccount(ctx context.Context, messages *clitext.Messages, store accounts.Store, vendor string, name contracts.ProfileName, reload func(context.Context, string) string, input io.Reader, output io.Writer) error {
	lang := clitext.ClientLanguage()
	translator := messages.For(lang)
	dir, err := store.OpenForLogin(ctx, accounts.OSRunner, vendor, name)
	if err != nil {
		return err
	}
	env, err := declaration.ProfileEnv(vendor, dir)
	if err != nil {
		return err
	}
	login, err := accounts.LoginCommand(ctx, vendor)
	if err != nil {
		return err
	}
	login.Env = backend.MergeEnv(os.Environ(), env)
	login.Stdin, login.Stdout, login.Stderr = input, output, os.Stderr
	if runErr := login.Run(); runErr != nil {
		return messages.CausedFailure(lang, runErr, clitext.AccountLoginFailed, clitext.Params{
			clitext.ParamVendor: vendor,
			clitext.ParamName:   string(name),
		})
	}
	if err := writeText(output, translator, clitext.AccountAdded, clitext.Params{
		clitext.ParamVendor: vendor,
		clitext.ParamName:   string(name),
		clitext.ParamState:  accounts.StateOf(ctx, accounts.OSRunner, vendor, env).Text(translator),
	}); err != nil {
		return err
	}
	if listed := reload(ctx, vendor); listed != "" {
		return emitf(output, "%s\n", listed)
	}
	return nil
}

func modelReload(messages *clitext.Messages) func(context.Context, string) string {
	return func(ctx context.Context, vendor string) string {
		refreshed, err := agentlaunch.DefaultModelDiscovery(messages).RefreshVendor(ctx, plugin.Default.Backends(), vendor)
		if err != nil {
			slog.Warn("models listed after the sign-in were not saved", "vendor", vendor, "err", err)
		}
		if len(refreshed) == 0 {
			return ""
		}
		return modelcmd.RefreshText(messages, clitext.ClientLanguage(), refreshed)
	}
}

func removeAccount(ctx context.Context, messages *clitext.Messages, needs accountcmd.Needs, vendor string, name contracts.ProfileName, input io.Reader, output io.Writer) error {
	if err := needs.Refuse(vendor, name); err != nil {
		return err
	}
	translator := messages.For(clitext.ClientLanguage())
	prompt := translator.Text(clitext.AccountRemovePrompt, clitext.Printable(clitext.Params{clitext.ParamVendor: vendor, clitext.ParamName: string(name)}))
	if textErr := translator.Err(); textErr != nil {
		return textErr
	}
	if promptErr := emitf(output, "%s", prompt); promptErr != nil {
		return promptErr
	}
	answer, err := bufio.NewReader(input).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return messages.CausedFailure(clitext.ClientLanguage(), err, clitext.AccountReadConfirmation, clitext.Params{})
	}
	if !confirmed(answer) {
		return writeText(output, translator, clitext.AccountCancelled, nil)
	}
	text, err := needs.Remove(ctx, vendor, name)
	if err != nil {
		return err
	}
	return emitf(output, "%s\n", text)
}

func confirmed(answer string) bool {
	switch strings.ToLower(strings.TrimSpace(answer)) {
	case "oui", "o", "yes", "y":
		return true
	}
	return false
}
