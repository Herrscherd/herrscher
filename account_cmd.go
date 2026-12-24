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

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/accounts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/declaration"
	"github.com/Herrscherd/herrscher/core/host"
	"github.com/Herrscherd/herrscher/core/termpaint"
)

const accountArgCount = 2

var errAccountUsage = errors.New("account usage")

func rootTerminalRuns(layout host.RuntimeLayout, messages *clitext.Messages, hostMessages *clitext.Messages) host.TerminalRuns {
	runs := host.TerminalRuns{
		host.TerminalKey("account", "list"):                          accountListRun(messages),
		host.TerminalKey("account", "add"):                           accountAddRun(messages, hostMessages),
		host.TerminalKey("account", "remove"):                        accountRemoveRun(messages, hostMessages),
		host.TerminalKey("account", "default"):                       accountDefaultRun(messages, hostMessages),
		host.TerminalKey(connectVerb, connectSubStatus):              connectTerminalRun(messages, connectVerb, connectSubStatus),
		host.TerminalKey(connectVerb, connectSubLogin):               connectTerminalRun(messages, connectVerb, connectSubLogin),
		host.TerminalKey(connectVerb, connectSubLogout):              connectTerminalRun(messages, connectVerb, connectSubLogout),
		host.TerminalKey(host.ProxyVerb, host.ProxyCommand.String()): proxyTerminalRun(layout, messages, hostMessages, host.ProxyCommand),
		host.TerminalKey(host.ProxyVerb, host.ProxyEvents.String()):  proxyTerminalRun(layout, messages, hostMessages, host.ProxyEvents),
	}
	maps.Copy(runs, manageTerminalRuns(messages, hostMessages))
	return runs
}

func accountListRun(messages *clitext.Messages) host.TerminalRun {
	return func(ctx context.Context, _ contracts.Input) (contracts.Result, error) {
		return contracts.Result{}, accountStoreRun(messages, func(store accounts.Store) error {
			return listAccounts(ctx, messages, store, os.Stdout)
		})
	}
}

func accountAddRun(messages *clitext.Messages, hostMessages *clitext.Messages) host.TerminalRun {
	return func(ctx context.Context, input contracts.Input) (contracts.Result, error) {
		return contracts.Result{}, accountStoreRun(messages, func(store accounts.Store) error {
			vendor, name, err := accountArgs(messages, input.Rest)
			if err != nil {
				return err
			}
			return addAccount(ctx, messages, store, vendor, name, modelReload(messages, hostMessages), os.Stdin, os.Stdout)
		})
	}
}

func accountRemoveRun(messages *clitext.Messages, hostMessages *clitext.Messages) host.TerminalRun {
	return func(ctx context.Context, input contracts.Input) (contracts.Result, error) {
		return contracts.Result{}, accountStoreRun(messages, func(store accounts.Store) error {
			vendor, name, err := accountArgs(messages, input.Rest)
			if err != nil {
				return err
			}
			return removeAccount(ctx, messages, hostMessages, store, vendor, name, os.Stdin, os.Stdout)
		})
	}
}

func accountDefaultRun(messages *clitext.Messages, hostMessages *clitext.Messages) host.TerminalRun {
	return func(ctx context.Context, input contracts.Input) (contracts.Result, error) {
		return contracts.Result{}, accountStoreRun(messages, func(store accounts.Store) error {
			return setAccountDefault(ctx, messages, hostMessages, store, input.Rest)
		})
	}
}

func accountStoreRun(messages *clitext.Messages, run func(accounts.Store) error) error {
	home, err := os.UserHomeDir()
	if err != nil {
		return messages.CausedFailure(clitext.ClientLanguage(), err, clitext.AccountResolveHome, clitext.Params{})
	}
	return run(accounts.Store{Root: accounts.DefaultRoot(home)})
}

func setAccountDefault(ctx context.Context, messages *clitext.Messages, hostMessages *clitext.Messages, store accounts.Store, rest []string) error {
	vendor, name, err := accountArgs(messages, rest)
	if err != nil {
		return err
	}
	if setErr := store.SetDefault(ctx, vendor, name); setErr != nil {
		return setErr
	}
	translator := messages.For(clitext.ClientLanguage())
	if defaultErr := writeText(os.Stdout, translator, clitext.AccountDefault, clitext.Params{clitext.ParamVendor: vendor, clitext.ParamName: string(name)}); defaultErr != nil {
		return defaultErr
	}
	return warnResumingSessions(messages, hostMessages, vendor, os.Stdout)
}

func accountUsage(messages *clitext.Messages, lang i18n.Language) error {
	return messages.Failure(lang, errAccountUsage, clitext.AccountUsage, nil)
}

func accountArgs(messages *clitext.Messages, args []string) (string, contracts.ProfileName, error) {
	if len(args) != accountArgCount {
		return "", "", accountUsage(messages, clitext.ClientLanguage())
	}
	if _, err := declaration.HomeEnv(args[0]); err != nil {
		return "", "", err
	}
	name, err := contracts.ParseProfileName(args[1])
	if err != nil {
		return "", "", err
	}
	return args[0], name, nil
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

func listAccounts(ctx context.Context, messages *clitext.Messages, store accounts.Store, output io.Writer) error {
	translator := messages.For(clitext.ClientLanguage())
	profiles, err := store.List()
	if err != nil {
		return err
	}
	native := translator.Text(clitext.AccountNativeLabel, nil)
	for _, vendor := range declaration.ProfileKinds() {
		if err := emitf(output, "%-8s %-10s %s\n", vendor, native, loginState(ctx, translator, vendor, nil)); err != nil {
			return err
		}
	}
	for _, profile := range profiles {
		env, err := declaration.ProfileEnv(profile.Vendor, profile.Dir)
		if err != nil {
			continue
		}
		marker := ""
		if profile.Default {
			marker = " " + translator.Text(clitext.DefaultMarker, nil)
		}
		if err := emitf(output, "%-8s %-10s %s%s\n", termpaint.Escape(profile.Vendor).String(), termpaint.Escape(profile.Name).String(), loginState(ctx, translator, profile.Vendor, env), marker); err != nil {
			return err
		}
	}
	return translator.Err()
}

func loginState(ctx context.Context, translator *clitext.Translator, vendor string, env map[string]string) string {
	connected, err := accounts.Status(ctx, accounts.OSRunner, vendor, env)
	switch {
	case err != nil:
		return translator.Text(clitext.AccountStateUnknown, nil)
	case connected:
		return translator.Text(clitext.AccountStateConnected, nil)
	}
	return translator.Text(clitext.AccountStateDisconnected, nil)
}

func addAccount(ctx context.Context, messages *clitext.Messages, store accounts.Store, vendor string, name contracts.ProfileName, reload func(context.Context, string) string, input io.Reader, output io.Writer) error {
	lang := clitext.ClientLanguage()
	translator := messages.For(lang)
	dir, err := store.Create(vendor, name)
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
	login.Env = contracts.MergeEnv(os.Environ(), env)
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
		clitext.ParamState:  loginState(ctx, translator, vendor, env),
	}); err != nil {
		return err
	}
	if listed := reload(ctx, vendor); listed != "" {
		return emitf(output, "%s\n", listed)
	}
	return nil
}

func modelReload(messages *clitext.Messages, hostMessages *clitext.Messages) func(context.Context, string) string {
	return func(ctx context.Context, vendor string) string {
		refreshed, err := host.DefaultModelDiscovery(hostMessages).RefreshVendor(ctx, contracts.Default.Backends(), vendor)
		if err != nil {
			slog.Warn("models listed after the sign-in were not saved", "vendor", vendor, "err", err)
		}
		return refreshed.Text(messages, clitext.ClientLanguage())
	}
}

func removeAccount(ctx context.Context, messages *clitext.Messages, hostMessages *clitext.Messages, store accounts.Store, vendor string, name contracts.ProfileName, input io.Reader, output io.Writer) error {
	translator := messages.For(clitext.ClientLanguage())
	defaultName, err := store.Default(vendor)
	if err != nil {
		return err
	}
	users, err := host.ProfileUsers(hostMessages, vendor, string(name), defaultName == string(name))
	if err != nil {
		return err
	}
	if refuseErr := refuseProfileInUse(messages, vendor, name, users); refuseErr != nil {
		return refuseErr
	}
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
	return store.Remove(ctx, vendor, name, false)
}

func refuseProfileInUse(messages *clitext.Messages, vendor string, name contracts.ProfileName, users []string) error {
	if len(users) == 0 {
		return nil
	}
	return messages.Failure(clitext.ClientLanguage(), accounts.ErrInUse, clitext.AccountInUse, clitext.Params{
		clitext.ParamVendor:   vendor,
		clitext.ParamName:     string(name),
		clitext.ParamSessions: strings.Join(users, ", "),
	})
}

func warnResumingSessions(messages *clitext.Messages, hostMessages *clitext.Messages, vendor string, output io.Writer) error {
	names, err := host.ResumingSessions(hostMessages, vendor)
	if err != nil {
		return err
	}
	return warnResuming(messages, vendor, names, output)
}

func warnResuming(messages *clitext.Messages, vendor string, names []string, output io.Writer) error {
	if len(names) == 0 {
		return nil
	}
	translator := messages.For(clitext.ClientLanguage())
	return writeText(output, translator, clitext.AccountResuming, clitext.Params{
		clitext.ParamCount:    len(names),
		clitext.ParamVendor:   vendor,
		clitext.ParamSessions: strings.Join(names, ", "),
	})
}

func confirmed(answer string) bool {
	switch strings.ToLower(strings.TrimSpace(answer)) {
	case "oui", "o", "yes", "y":
		return true
	}
	return false
}
