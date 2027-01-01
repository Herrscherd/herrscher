// Command herrscher is the composition root and CLI for a Herrscher host: it wires
// the registered gateway/backend/orchestrator plugins and the core into one
// binary. It exposes the always-on daemon (serve/bridge/service), the session
// verbs, and the host self-management verbs (init/plugin/update/install). It
// stays gateway-agnostic: it never imports a concrete chat adapter, driving
// platforms only through the contracts gateway port. Output is deliberately
// minimal so an LLM driving it spends few tokens.
//
// Config (env): the active gateway plugin declares its own required vars;
// the host resolves them generically.
package main

import (
	"cmp"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"golang.org/x/term"

	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher-contracts/plugin"
	"github.com/Herrscherd/herrscher/core/agenttools"
	"github.com/Herrscherd/herrscher/core/backends"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/condensecmd"
	"github.com/Herrscherd/herrscher/core/declaration"
	"github.com/Herrscherd/herrscher/core/envx"
	"github.com/Herrscherd/herrscher/core/errortext"
	"github.com/Herrscherd/herrscher/core/health/healthcmd"
	"github.com/Herrscherd/herrscher/core/host"
	"github.com/Herrscherd/herrscher/core/operatorterminal"
	"github.com/Herrscherd/herrscher/core/startupsecret"
	"github.com/Herrscherd/herrscher/internal/errwriter"
	"github.com/Herrscherd/herrscher/manage"
)

var (
	errUnknownCommand  = errors.New("unknown command")
	errUnknownArgument = errors.New("unknown argument")
)

func main() {
	os.Exit(run())
}

func run() int {
	if err := envx.ReachUserCommands(); err != nil {
		slog.Debug("user commands not on the PATH", "err", err)
	}
	return runWith(host.ProductionRuntime())
}

func runWith(layout host.RuntimeLayout) int {
	if len(os.Args) == 2 && (os.Args[1] == "version" || os.Args[1] == "--version") {
		out := errwriter.New(os.Stdout)
		out.Println(herrscherVersion())
		return writeFailureCode(out)
	}

	messages := clitext.NewMessages()
	if refuseBrokenCatalogs(messages, os.Stderr) || refuseBrokenPlugins(messages, clitext.ClientLanguage(), os.Stderr) {
		return refusalExit(os.Args[1:])
	}

	if err := host.HardenProcess(); err != nil {
		fmt.Fprintln(os.Stderr, cliErrorLine(render(messages, clitext.ClientLanguage(), clitext.ProcessNotHardened, nil)+messages.CauseDetail(clitext.ClientLanguage(), err)))
	}
	if err := loadHostEnv(messages); err != nil {
		return reportError(messages, err)
	}
	startupsecret.CaptureAll()
	hideGatewayKeys()
	plugin.Default.PreferBackend(backends.Preferred())

	ctx, stop := notifyStop(context.Background())
	defer stop()

	if len(os.Args) < minArgsWithCommand {
		return reportOutcome(ctx, messages, runWithoutCommand(ctx, messages))
	}

	cmd := os.Args[1]
	args := os.Args[2:]

	if task, ok := promptOf(cmd, args); ok {
		if task.Text == "" {
			fmt.Fprintln(os.Stderr, render(messages, clitext.ClientLanguage(), clitext.TaskNeedsText, clitext.Params{clitext.ParamVerb: cmd}))
			return exitUsage
		}
		return reportOutcome(ctx, messages, runPrompt(ctx, layout, messages, task))
	}

	switch cmd {
	case "-h", "--help", "help":
		if err := usage(messages, clitext.ClientLanguage()); err != nil {
			return reportError(messages, err)
		}
		return 0
	}

	return outcomeReporterFor(messages, cmd)(ctx, runCommand(ctx, layout, messages, cmd, args))
}

const exitToolCallBlocked = 2

func refusalExit(args []string) int {
	if len(args) > 1 && args[0] == "approve" && args[1] == "hook" {
		return exitToolCallBlocked
	}
	return 1
}

func refuseBrokenCatalogs(messages *clitext.Messages, stderr io.Writer) bool {
	err := messages.Err()
	if err == nil {
		return false
	}
	errwriter.New(stderr).Println(err)
	return true
}

func refuseBrokenPlugins(messages *clitext.Messages, lang i18n.Language, stderr io.Writer) bool {
	refused := refuseRefusedPlugins(messages, lang, stderr)
	if err := cmp.Or(declaration.ValidateDeclarations(), declaration.ValidatePlugins(plugin.Default.Plugins()), manage.ValidateSetups(plugin.Default.Plugins())); err != nil {
		errwriter.New(stderr).Println(localizeDeclarationError(messages, lang, err))
		return true
	}
	return refused
}

func localizeDeclarationError(messages *clitext.Messages, lang i18n.Language, err error) string {
	var declErr *declaration.Error
	if !errors.As(err, &declErr) {
		return err.Error()
	}
	text, textErr := messages.Text(lang, clitext.HostErrDeclaration, clitext.Params{
		clitext.ParamKind: declErr.Plugin,
	})
	if textErr != nil {
		return err.Error()
	}
	return text + messages.CauseDetail(lang, declErr.Err)
}

func refuseRefusedPlugins(messages *clitext.Messages, lang i18n.Language, stderr io.Writer) bool {
	refusals := plugin.Default.Refusals()
	for _, refusal := range refusals {
		errwriter.New(stderr).Println(refusedPluginLine(messages, lang, refusal))
	}
	return len(refusals) > 0
}

func refusedPluginLine(messages *clitext.Messages, lang i18n.Language, refusal plugin.Refusal) string {
	reason := render(messages, lang, envPrefixReasonKey(refusal.Rule), nil)
	return render(messages, lang, clitext.PluginEnvPrefixRefused, refusedPluginParams(refusal, reason))
}

func refusedPluginParams(refusal plugin.Refusal, reason string) clitext.Params {
	return clitext.Params{
		clitext.ParamKind:   refusal.Kind,
		clitext.ParamPrefix: refusal.Prefix,
		clitext.ParamReason: reason,
	}
}

func envPrefixReasonKey(rule plugin.EnvPrefixRule) clitext.Key {
	return envPrefixReasonKeys()[rule]
}

func envPrefixReasonKeys() map[plugin.EnvPrefixRule]clitext.Key {
	return map[plugin.EnvPrefixRule]clitext.Key{
		plugin.EnvPrefixEmpty:    clitext.PluginEnvPrefixEmpty,
		plugin.EnvPrefixTooShort: clitext.PluginEnvPrefixTooShort,
		plugin.EnvPrefixShape:    clitext.PluginEnvPrefixShape,
		plugin.EnvPrefixReserved: clitext.PluginEnvPrefixReserved,
	}
}

func loadHostEnv(messages *clitext.Messages) error {
	lang := clitext.ClientLanguage()
	if explicitPath := os.Getenv(envFileVar); explicitPath != "" {
		return loadEnvFile(context.Background(), messages, absoluteOrSame(explicitPath), lang)
	}
	return loadImplicitEnvFile(messages, lang)
}

func loadImplicitEnvFile(messages *clitext.Messages, lang i18n.Language) error {
	path := absoluteOrSame(implicitEnvFile)
	if loadErr := loadEnvFile(context.Background(), messages, path, lang); loadErr != nil {
		warnEnvContinuing(messages, lang, loadErr)
	} else if fileExists(path) {
		return os.Setenv(envFileVar, path)
	}
	return nil
}

func warnEnvContinuing(messages *clitext.Messages, lang i18n.Language, loadErr error) {
	fmt.Fprintln(os.Stderr, cliErrorLine(render(messages, lang, clitext.EnvContinuing, nil)+messages.CauseDetail(lang, loadErr)))
}

func absoluteOrSame(path string) string {
	if absolute, err := filepath.Abs(path); err == nil {
		return absolute
	}
	return path
}

func fileExists(path string) bool {
	_, err := os.Stat(filepath.Clean(path))
	return err == nil
}

func runWithoutCommand(ctx context.Context, messages *clitext.Messages) error {
	onTerminal := term.IsTerminal(int(os.Stdout.Fd()))
	firstRun := manage.FirstRun()
	if firstRun && onTerminal && term.IsTerminal(int(os.Stdin.Fd())) {
		return exitCodeError(manage.SetupRun(ctx, messages, command.Input{}))
	}
	if firstRun {
		fmt.Fprintln(os.Stderr, render(messages, clitext.ClientLanguage(), clitext.FirstRunHint, clitext.Params{clitext.ParamCommand: setupCommand()}))
		return usageExit(messages)
	}
	return runDaemonStatus(ctx, messages, onTerminal)
}

type verbHandler func(ctx context.Context, layout host.RuntimeLayout, messages *clitext.Messages, args []string) error

func verbHandlers() map[string]verbHandler {
	return map[string]verbHandler{
		"install": runManage(manage.InstallCmd),
		"update":  runManage(manage.UpdateCmd),
		"bridge": func(ctx context.Context, _ host.RuntimeLayout, messages *clitext.Messages, args []string) error {
			return runBridge(ctx, messages, args)
		},
		"serve": func(ctx context.Context, layout host.RuntimeLayout, messages *clitext.Messages, args []string) error {
			return runServe(ctx, layout, messages, args, serveDaemon)
		},
		"plugin-host": func(ctx context.Context, _ host.RuntimeLayout, messages *clitext.Messages, args []string) error {
			return runPluginHost(ctx, messages, args)
		},
		"agent":        runOnClient("agent"),
		"host":         runOnClient("host"),
		"memory":       runOnClient("memory"),
		"models":       runOnClient("models"),
		"role":         runOnClient("role"),
		"worktree":     runWorktree,
		"session":      runSession,
		attachVerbName: runAttach,
		"approve":      runApprove,
		condensecmd.Name: func(ctx context.Context, _ host.RuntimeLayout, messages *clitext.Messages, args []string) error {
			return runCondense(ctx, messages, args)
		},
		"service": func(ctx context.Context, _ host.RuntimeLayout, messages *clitext.Messages, args []string) error {
			return runService(ctx, messages, args)
		},
		healthcmd.Name: runHealth,
		usageVerb:      runUsage,
		"vault":        runVault,
		"whoami": func(ctx context.Context, _ host.RuntimeLayout, messages *clitext.Messages, args []string) error {
			return runWhoami(ctx, messages, args)
		},
		mcpVerb: runMCP,
	}
}

func runManage(execute func(ctx context.Context, messages *clitext.Messages, args []string) int) verbHandler {
	return func(ctx context.Context, _ host.RuntimeLayout, messages *clitext.Messages, args []string) error {
		return exitCodeError(execute(ctx, messages, args))
	}
}

func runOnClient(family string) verbHandler {
	return func(ctx context.Context, layout host.RuntimeLayout, messages *clitext.Messages, args []string) error {
		return runRegistryVerb(ctx, layout, messages, family, args)
	}
}

func runWorktree(ctx context.Context, layout host.RuntimeLayout, messages *clitext.Messages, args []string) error {
	if agenttools.IsWorktreeFacade(args) {
		return agenttools.RunWorktree(ctx, messages, args)
	}
	return runRegistryVerb(ctx, layout, messages, "worktree", args)
}

func runCommand(ctx context.Context, layout host.RuntimeLayout, messages *clitext.Messages, cmd string, args []string) error {
	if operatorterminal.IsBotToken(cmd, args) && os.Getenv(envx.CommandSocketVar) == "" {
		return runBotToken(ctx, messages, args[1:])
	}
	if handler, ok := verbHandlers()[cmd]; ok {
		return handler(ctx, layout, messages, args)
	}
	if connector, ok := terminalConnector(cmd); ok {
		return runConnector(ctx, layout, messages, connector, args)
	}
	if handled, err := runRootTerminal(ctx, layout, messages, append([]string{cmd}, args...)); handled {
		return err
	}
	return runForwarded(ctx, layout, messages, cmd, args)
}

func familyUsage(lang i18n.Language, reg *cli.Registry, args []string) (bool, error) {
	if len(args) != 1 {
		return false, nil
	}
	text, found, err := reg.FamilyUsage(lang, args[0])
	if err != nil || !found {
		return err != nil, err
	}
	return true, writeCLIText(os.Stdout, text)
}

func runRootTerminal(ctx context.Context, layout host.RuntimeLayout, messages *clitext.Messages, args []string) (bool, error) {
	lang := clitext.ClientLanguage()
	reg, err := operatorterminal.NewRegistry(messages, rootTerminalRuns(layout, messages), lang)
	if err != nil {
		return true, err
	}
	if _, _, found := reg.Index().Resolve(args); !found {
		return familyUsage(lang, reg, args)
	}
	return true, dispatchAndPrint(host.WithLocalOperator(ctx), messages, reg, args, lang)
}

func runForwarded(ctx context.Context, layout host.RuntimeLayout, messages *clitext.Messages, cmd string, args []string) error {
	lang := clitext.ClientLanguage()
	out, code, derr := dispatchUnknown(ctx, messages, lang, cmd, args, func(ctx context.Context, argv []string) (string, bool, error) {
		return forwardUnknownVerb(ctx, layout, argv)
	})
	if code != 0 {
		fmt.Fprintln(os.Stderr, forwardedFailureLine(messages, lang, derr))
		if err := usage(messages, lang); err != nil {
			return err
		}
		return exitStatusError{code: code}
	}
	if derr != nil {
		return errortext.Localize(messages, lang, derr)
	}
	if out == "" {
		return nil
	}
	return writeCLIText(os.Stdout, out)
}

func forwardedFailureLine(messages *clitext.Messages, lang i18n.Language, derr error) string {
	return cliErrorLine(render(messages, lang, clitext.ErrorLine, nil) + messages.CauseDetail(lang, errortext.Localize(messages, lang, derr)))
}

func exitCodeError(code int) error {
	if code == 0 {
		return nil
	}
	return exitStatusError{code: code}
}

type exitStatusError struct {
	code int
}

func (s exitStatusError) Error() string {
	return fmt.Sprintf("exit status %d", s.code)
}

func reportError(messages *clitext.Messages, err error) int {
	return reportErrorTo(messages, os.Stderr, err)
}

func reportErrorTo(messages *clitext.Messages, stderr io.Writer, err error) int {
	if err == nil {
		return 0
	}
	var status exitStatusError
	if errors.As(err, &status) {
		return status.code
	}
	line := cliErrorLine(render(messages, clitext.ClientLanguage(), clitext.ErrorLine, nil) + messages.CauseDetail(clitext.ClientLanguage(), err))
	if _, writeErr := fmt.Fprintln(stderr, line); writeErr != nil {
		slog.Warn("write error line", "err", writeErr)
	}
	return 1
}

func dispatchUnknown(ctx context.Context, messages *clitext.Messages, lang i18n.Language, cmd string, args []string, fwd func(context.Context, []string) (string, bool, error)) (string, int, error) {
	out, handled, derr := fwd(ctx, append([]string{cmd}, args...))
	if !handled {
		return "", exitUsage, renderError(messages, lang, errUnknownCommand, clitext.CommandUnknown, clitext.Params{clitext.ParamName: strconv.Quote(cmd)})
	}
	return out, 0, derr
}

func channelFlag(messages *clitext.Messages, flags *flag.FlagSet) *string {
	translator := messages.For(clitext.ClientLanguage())
	channel := flags.String("channel", "", translator.Text(clitext.FlagChannel, nil))
	flags.StringVar(channel, "c", "", translator.Text(clitext.FlagChannelShort, nil))
	if err := translator.Err(); err != nil {
		slog.Error("channel flag help", "err", err)
	}
	return channel
}

func runWhoami(ctx context.Context, messages *clitext.Messages, args []string) error {
	lang := clitext.ClientLanguage()
	input, err := operatorterminal.ParseWhoami(messages, args)
	if err != nil {
		return cli.Localize(messages, err, lang)
	}
	if len(input.Rest) > 0 {
		return renderError(messages, lang, errUnknownArgument, clitext.WhoamiUnknownArgument, clitext.Params{clitext.ParamArg: strconv.Quote(input.Rest[0])})
	}
	out, err := operatorterminal.Whoami(ctx, messages, lang, input.JSON)
	if err != nil {
		return err
	}
	return writeCLIText(os.Stdout, out)
}

func writeFailureCode(w *errwriter.Writer) int {
	if w.Err() != nil {
		return 1
	}
	return 0
}

func render(messages *clitext.Messages, lang i18n.Language, key clitext.Key, params clitext.Params) string {
	translator := messages.For(lang)
	text := translator.Text(key, clitext.Printable(params))
	if err := translator.Err(); err != nil {
		slog.Error("render message", "key", key, "err", err)
	}
	return text
}

func renderError(messages *clitext.Messages, lang i18n.Language, cause error, key clitext.Key, params clitext.Params) error {
	text, err := messages.Text(lang, key, params)
	if err != nil {
		return err
	}
	return renderedError{text: text, cause: cause}
}

func renderCaused(messages *clitext.Messages, lang i18n.Language, cause error, key clitext.Key, params clitext.Params) error {
	text, err := messages.Text(lang, key, params)
	if err != nil {
		return err
	}
	return renderedError{text: text + messages.CauseDetail(lang, cause), cause: cause}
}

type renderedError struct {
	text  string
	cause error
}

func (e renderedError) Error() string { return e.text }

func (e renderedError) Unwrap() error { return e.cause }

func commandName() string {
	return strings.TrimSuffix(filepath.Base(os.Args[0]), ".exe")
}

func setupCommand() string {
	return commandName() + " setup run"
}
