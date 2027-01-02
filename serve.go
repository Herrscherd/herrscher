package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/gateway"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher-contracts/plugin"
	"github.com/Herrscherd/herrscher/core/agentlaunch"
	"github.com/Herrscherd/herrscher/core/backends"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/daemonclient"
	"github.com/Herrscherd/herrscher/core/daemonlock"
	"github.com/Herrscherd/herrscher/core/envx"
	"github.com/Herrscherd/herrscher/core/errortext"
	"github.com/Herrscherd/herrscher/core/gateways"
	"github.com/Herrscherd/herrscher/core/host"
	"github.com/Herrscherd/herrscher/core/instance"
	"github.com/Herrscherd/herrscher/core/language"
	"github.com/Herrscherd/herrscher/core/plugincmd"
	"github.com/Herrscherd/herrscher/core/scope"
	"github.com/Herrscherd/herrscher/core/statedir"
	"github.com/Herrscherd/herrscher/manage"
	"github.com/Herrscherd/herrscher/platformtext"
)

func withCompactionConfig(opts *host.Options, cfg config.Config) {
	opts.CompactPercent = cfg.CompactAt
	opts.CompactStack = cfg.CompactStack
	opts.ContextLimits = cfg.ContextLimits
}

type serveFunc func(ctx context.Context, layout host.RuntimeLayout, messages *clitext.Messages, args []string, cfg config.Config, langs language.Languages) error

func runServe(ctx context.Context, layout host.RuntimeLayout, messages *clitext.Messages, args []string, serve serveFunc) error {
	cfg, err := host.LoadConfig(messages, scanFlag(args, "config", config.DefaultPath()))
	if err != nil {
		return errortext.Localize(messages, clitext.ClientLanguage(), err)
	}
	langs, err := serveLanguages(slog.Default(), cfg, args)
	if err != nil {
		return err
	}
	return serve(ctx, layout, messages, args, cfg, langs)
}

func serveDaemon(ctx context.Context, layout host.RuntimeLayout, messages *clitext.Messages, args []string, cfg config.Config, langs language.Languages) error {
	return serveWith(ctx, layout, messages, args, cfg, langs)
}

func serveLanguages(log *slog.Logger, cfg config.Config, args []string) (language.Languages, error) {
	return prepareLanguages(log, cfg, stateFlagPath(args))
}

func prepareLanguages(log *slog.Logger, cfg config.Config, statePath string) (language.Languages, error) {
	stored, err := host.StoredOperatorLanguage(statePath)
	if err != nil {
		log.Warn("operator language setting unreadable, using the configured one", "err", err)
	}
	langs := language.Resolve(log, cfg.Language, stored)
	if !language.Explicit(cfg.Language) && stored == "" {
		return langs, nil
	}
	if err := language.Export(langs.Operator); err != nil {
		return language.Languages{}, err
	}
	return langs, nil
}

func homeRef(cfg config.Config) *host.HomeRef {
	if cfg.Home == nil || cfg.Home.ID == "" {
		return nil
	}
	return &host.HomeRef{ID: cfg.Home.ID, Type: cfg.Home.Type}
}

func serveWith(ctx context.Context, layout host.RuntimeLayout, messages *clitext.Messages, args []string, cfg config.Config, langs language.Languages) error {
	usage, err := serveFlagUsageIn(messages, langs.Operator)
	if err != nil {
		return err
	}
	flags := flag.NewFlagSet("serve", flag.ContinueOnError)
	parsed := defineServeFlags(flags, cfg, usage)
	if parseErr := flags.Parse(args); parseErr != nil {
		if errors.Is(parseErr, flag.ErrHelp) {
			return nil
		}
		return parseErr
	}
	if *parsed.envFile != "" {
		if loadErr := adoptEnvFile(ctx, messages, *parsed.envFile, langs.Operator); loadErr != nil {
			return loadErr
		}
	}
	remoteMemory, err := servedRemoteMemory(messages, langs.Operator)
	if err != nil {
		return err
	}
	if remoteMemory != nil {
		defer closeLogged(slog.Default(), "remote memory", remoteMemory)
	}
	defaultCmd, err := defaultCommand(messages, langs.Operator, *parsed.cmd)
	if err != nil {
		return err
	}
	prices := agentlaunch.PriceSourceFor(*parsed.state)
	models := agentlaunch.ModelDiscoveryFor(messages, *parsed.state, prices)
	home := homeRef(cfg)

	unlock, err := daemonlock.State(*parsed.state)
	if err != nil {
		return errortext.Localize(messages, langs.Operator, err)
	}
	defer unlock()

	if skillsErr := installShippedSkills(ctx, messages, langs.Operator); skillsErr != nil {
		return skillsErr
	}

	started := startGateways(ctx, messages, langs.Operator)
	opts := started.hubOptions(host.Options{
		Warnings:        os.Stderr,
		StatePath:       *parsed.state,
		Runtime:         layout,
		Language:        langs.Operator,
		DefaultLanguage: langs.Default,
		Models:          models,
		Prices:          prices,
		DefaultCmd:      defaultCmd,
		HealthAddr:      *parsed.healthAddr,
		StatusChannel:   *parsed.statusChannel,
		Instance:        servedInstanceRequest(*parsed.instance, cfg),
		Home:            home,
		Workspace:       cfg.Workspace,
		Source:          cfg.Source,
		RemoteMemory:    remoteMemory,
		MemoryInstance:  memoryInstance(),
		ConfigPath:      *parsed.config,

		InstallableGateways: manage.InstallableGateways(),
	})

	withCompactionConfig(&opts, cfg)

	if listErr := models.EnsureListed(ctx, plugin.Default.Backends()); listErr != nil {
		slog.Warn("no model listed yet", "err", listErr)
	}
	stopModels := models.Start(ctx, plugin.Default.Backends())
	defer stopModels()
	restoreLog, err := captureDaemonLog(*parsed.state)
	if err != nil {
		return err
	}
	defer restoreStderr(restoreLog)
	return runHub(ctx, messages, started.gws, started.closers, opts)
}

func restoreStderr(restore func() error) {
	if err := restore(); err != nil {
		slog.Error("restore stderr", "err", err)
	}
}

type gatewayStatus interface {
	Unconfigured() []string
	AwaitPending(ctx context.Context, window time.Duration, note func(failures []string, in time.Duration)) int
	Failures() []string
	Refused() []string
}

func gatewayNotices(ctx context.Context, hub gatewayStatus, emit func(clitext.Key, clitext.Params, string)) {
	for _, f := range hub.Unconfigured() {
		emit(clitext.ServeGatewaySkipped, nil, f)
	}
	for _, kind := range hub.Refused() {
		emit(clitext.ServeGatewayRefused, escapedParam(clitext.ParamKind, kind), "")
	}
	hub.AwaitPending(ctx, gateways.RetryWindow, func(failures []string, wait time.Duration) {
		for _, f := range failures {
			emit(clitext.ServeGatewayRetrying, clitext.Params{clitext.ParamWait: wait.String()}, f)
		}
	})
	for _, f := range hub.Failures() {
		emit(clitext.ServeGatewayUnavailable, nil, f)
	}
}

type startedGateways struct {
	gws      []host.Deps
	closers  []gateway.Gateway
	commands plugincmd.Collected
	live     func() []host.Deps
}

func startGateways(ctx context.Context, messages *clitext.Messages, lang i18n.Language) startedGateways {
	return startGatewaysWith(ctx, messages, lang, os.Stderr, buildConfiguredHub)
}

func buildConfiguredHub(ctx context.Context) (*gateways.Hub, error) {
	return gateways.Build(ctx, plugin.Default.Gateways(), os.Getenv)
}

func reportGatewayLine(stderr io.Writer, line string) {
	if _, err := fmt.Fprintln(stderr, line); err != nil {
		slog.Warn("write gateway notice", "err", err)
	}
}

func startGatewaysWith(ctx context.Context, messages *clitext.Messages, lang i18n.Language, stderr io.Writer, buildHub func(context.Context) (*gateways.Hub, error)) startedGateways {
	hub, err := buildHub(ctx)
	if err != nil {
		reportGatewayLine(stderr, gatewayUnavailableLine(messages, lang, err))
		return startedGateways{live: func() []host.Deps { return nil }}
	}
	gatewayNotices(ctx, hub, func(key clitext.Key, params clitext.Params, cause string) {
		reportGatewayLine(stderr, renderCausedLine(messages, lang, key, params, cause))
	})
	return startedFrom(hub)
}

func startedFrom(hub *gateways.Hub) startedGateways {
	raw := hubGateways(hub)
	gws, closers, commands := bindGateways(raw)
	return startedGateways{gws: gws, closers: closers, commands: commands, live: liveGateways(hub)}
}

func (started startedGateways) hubOptions(opts host.Options) host.Options {
	opts.GatewayCommands = started.commands
	opts.LiveGateways = started.live
	return opts
}

func liveGateways(hub *gateways.Hub) func() []host.Deps {
	return func() []host.Deps {
		sets := hubGateways(hub)
		for idx := range sets {
			sets[idx].Gateway = gateway.Degrade(sets[idx].Gateway)
		}
		return sets
	}
}

func hubGateways(hub *gateways.Hub) []host.Deps {
	var sets []host.Deps
	for _, kind := range hub.Kinds() {
		if set, ok := hub.Get(kind); ok {
			sets = append(sets, set)
		}
	}
	return sets
}

func runHub(ctx context.Context, messages *clitext.Messages, gws []host.Deps, closers []gateway.Gateway, opts host.Options) error {
	return host.RunHub(ctx, messages, gws, closers, opts)
}

func bindGateways(sets []host.Deps) ([]host.Deps, []gateway.Gateway, plugincmd.Collected) {
	commands := plugincmd.Collect(sets)
	gws := make([]host.Deps, 0, len(sets))
	closers := make([]gateway.Gateway, 0, len(sets))
	for _, set := range sets {
		closers = append(closers, set.Gateway)
		set.Gateway = gateway.Degrade(set.Gateway)
		gws = append(gws, set)
	}
	return gws, closers, commands
}

func loadOperator(messages *clitext.Messages) (config.Config, language.Languages, error) {
	cfg, err := host.LoadConfig(messages, config.DefaultPath())
	if err != nil {
		return config.Config{}, language.Languages{}, errortext.Localize(messages, clitext.ClientLanguage(), err)
	}
	langs, err := prepareLanguages(slog.Default(), cfg, statedir.DefaultStatePath())
	return cfg, langs, err
}

func defaultCommand(messages *clitext.Messages, lang i18n.Language, configured string) (string, error) {
	command, err := backends.DefaultCommand(configured, backends.Preferred(), plugin.Default.Backends())
	if err != nil {
		return "", errortext.Localize(messages, lang, err)
	}
	return command, nil
}

func newOperatorRegistry(ctx context.Context, layout host.RuntimeLayout, messages *clitext.Messages, cfg config.Config, lang i18n.Language, ownsState bool) (*cli.Registry, error) {
	defaultCmd, err := defaultCommand(messages, lang, cfg.Cmd)
	if err != nil {
		return nil, err
	}
	built := buildGateways(ctx)
	home := homeRef(cfg)
	opts := host.Options{
		Warnings:   os.Stderr,
		Runtime:    layout,
		StatePath:  statedir.DefaultStatePath(),
		DefaultCmd: defaultCmd,
		Instance:   instanceRequest(cfg),
		Home:       home,
		Workspace:  cfg.Workspace,
		Source:     cfg.Source,
		OwnsState:  ownsState,
		Language:   lang,

		RemoteMemory: commandRemoteMemory(messages, lang),

		InstallableGateways: manage.InstallableGateways(),
	}
	withCompactionConfig(&opts, cfg)
	return host.NewRegistry(ctx, messages, built.sets, opts)
}

func runRegistryVerb(ctx context.Context, layout host.RuntimeLayout, messages *clitext.Messages, verb string, args []string) error {
	cfg, langs, err := loadOperator(messages)
	if err != nil {
		return err
	}
	reg, err := newOperatorRegistry(ctx, layout, messages, cfg, langs.Client, false)
	if err != nil {
		return err
	}
	return dispatchAndPrint(host.WithLocalOperator(ctx), messages, reg, append([]string{verb}, args...), langs.Client)
}

func dispatchAndPrint(ctx context.Context, messages *clitext.Messages, reg verbDispatcher, argv []string, lang i18n.Language) error {
	res, dispatchErr := reg.Dispatch(ctx, argv)
	status, withStatus := errors.AsType[exitStatusError](dispatchErr)
	if withStatus {
		dispatchErr = nil
	}
	out, err := cli.Render(messages, res, dispatchErr, reg.WantsJSON(argv), lang)
	if partial := cli.PartialOutputOf(err); partial != "" {
		if werr := writeCLIText(os.Stdout, partial); werr != nil {
			return werr
		}
	}
	if err != nil {
		return err
	}
	if out != "" {
		if err := writeCLIText(os.Stdout, out); err != nil {
			return err
		}
	}
	if withStatus {
		return status
	}
	return nil
}

const promptTimeout = 30 * time.Minute

type verbDispatcher interface {
	Dispatch(context.Context, []string) (contracts.Result, error)
	WantsJSON([]string) bool
}

func runPrompt(ctx context.Context, layout host.RuntimeLayout, messages *clitext.Messages, task task) error {
	name := sessionNameFor(task.Text)
	cfg, langs, err := loadOperator(messages)
	if err != nil {
		return err
	}
	reg, err := newPromptRegistry(ctx, layout, messages, cfg, langs.Client)
	if err != nil {
		return err
	}
	return runPromptWith(host.WithLocalOperator(ctx), messages, reg, name, task.Text, langs.Client, os.Stdout, os.Stderr)
}

func newPromptRegistry(ctx context.Context, layout host.RuntimeLayout, messages *clitext.Messages, cfg config.Config, lang i18n.Language) (*cli.Registry, error) {
	unlock, lockErr := daemonlock.State(statedir.DefaultStatePath())
	if _, held := errors.AsType[*daemonlock.HeldError](lockErr); held {
		return newOperatorRegistry(ctx, layout, messages, cfg, lang, false)
	}
	if lockErr != nil {
		return nil, errortext.Localize(messages, lang, lockErr)
	}
	defer unlock()
	return newOperatorRegistry(ctx, layout, messages, cfg, lang, true)
}

func createTaskSession(ctx context.Context, name string) []string {
	return append([]string{verbSession, "create", argName, name, "--terminal-only"},
		scope.LaunchFromEnv(ctx).Args()...)
}

func runPromptWith(ctx context.Context, messages *clitext.Messages, dispatcher verbDispatcher, name, prompt string, lang i18n.Language, stdout, stderr io.Writer) error {
	if _, err := dispatcher.Dispatch(ctx, createTaskSession(ctx, name)); err != nil {
		return err
	}
	if _, err := fmt.Fprintln(stderr, render(messages, lang, clitext.ServeSessionStarted, clitext.Params{clitext.ParamName: name})); err != nil {
		return err
	}
	argv := append([]string{verbSession, "seed", argName, name}, cli.FlagArg("task", prompt)...)
	argv = append(argv, "--timeout", promptTimeout.String())
	res, err := dispatcher.Dispatch(ctx, argv)
	wantsJSON := dispatcher.WantsJSON(argv)
	if err != nil {
		_, failure := cli.Render(messages, res, err, wantsJSON, lang)
		if partial := cli.PartialOutputOf(failure); partial != "" {
			if werr := writeCLIText(stdout, partial); werr != nil {
				return werr
			}
		}
		return renderCaused(messages, lang, failure, clitext.ServeSessionFailed, clitext.Params{clitext.ParamName: name})
	}
	reply, err := cli.Render(messages, res, nil, wantsJSON, lang)
	if err != nil {
		return err
	}
	if reply != "" {
		if err := writeCLIText(stdout, reply); err != nil {
			return err
		}
	}
	return nil
}

const forwardTimeout = 60 * time.Second

func forwardUnknownVerb(ctx context.Context, layout host.RuntimeLayout, argv []string) (string, bool, error) {
	return forwardWithin(ctx, forwardTimeout, layout, argv)
}

func forwardWithin(ctx context.Context, timeout time.Duration, layout host.RuntimeLayout, argv []string) (string, bool, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	return daemonclient.Forward(ctx, layout, statedir.DefaultStatePath(), configuredInstanceID(), argv)
}

func configuredInstanceID() string {
	configured := envx.Get("INSTANCE_ID")
	if configured == "" {
		cfg, err := config.Load(config.DefaultPath())
		if err == nil {
			configured = cfg.Instance
		}
	}
	return configured
}

type builtGateways struct {
	sets []host.Deps
}

func buildGateways(ctx context.Context) builtGateways {
	hub, err := gateways.Build(ctx, plugin.Default.Gateways(), os.Getenv)
	if err != nil {
		return builtGateways{}
	}
	return builtGateways{sets: hubGateways(hub)}
}

func servedInstanceRequest(fromFlag string, cfg config.Config) instance.Request {
	request := instanceRequest(cfg)
	request.Instance = instance.FirstSetting(instance.Setting{Value: fromFlag, From: instance.FromFlag}, request.Instance)
	request.ByFlag = true
	return request
}

func instanceRequest(cfg config.Config) instance.Request {
	return instance.Request{Instance: settingFrom("INSTANCE_ID", cfg.Instance), Owner: settingFrom("OWNER_ID", cfg.Owner)}
}

func settingFrom(variable, configured string) instance.Setting {
	return instance.FirstSetting(instance.Setting{Value: envx.Get(variable), From: instance.FromEnv}, instance.Setting{Value: configured, From: instance.FromConfig})
}

func stateFlagPath(args []string) string {
	return scanFlag(args, "state", statedir.DefaultStatePath())
}

type serveFlagUsage struct {
	config, state, cmd, healthAddr, statusChannel, instance, envFile string
}

func serveFlagUsageIn(messages *clitext.Messages, lang i18n.Language) (serveFlagUsage, error) {
	translator := messages.For(lang)
	platform := platformtext.For(lang)
	usage := serveFlagUsage{
		config:        translator.Text(clitext.ServeFlagConfig, nil),
		state:         translator.Text(clitext.ServeFlagState, nil),
		cmd:           translator.Text(clitext.ServeFlagCmd, nil),
		healthAddr:    translator.Text(clitext.ServeFlagHealthAddr, nil),
		statusChannel: translator.Text(clitext.ServeFlagStatusChannel, nil),
		instance:      platform.Text(platformtext.ServeFlagInstance),
		envFile:       platform.Text(platformtext.ServeFlagEnvFile),
	}
	return usage, errors.Join(translator.Err(), platform.Err())
}

type serveFlagValues struct {
	config, state, cmd, healthAddr, statusChannel, instance, envFile *string
}

func defineServeFlags(flags *flag.FlagSet, cfg config.Config, usage serveFlagUsage) serveFlagValues {
	return serveFlagValues{
		envFile:       flags.String("env-file", "", usage.envFile),
		config:        flags.String("config", config.DefaultPath(), usage.config),
		state:         flags.String("state", statedir.DefaultStatePath(), usage.state),
		cmd:           flags.String("cmd", cfg.Cmd, usage.cmd),
		healthAddr:    flags.String("health-addr", cfg.HealthAddr, usage.healthAddr),
		statusChannel: flags.String("status-channel", cfg.StatusChannel, usage.statusChannel),
		instance:      flags.String("instance", "", usage.instance),
	}
}

func serveFlagSet() *flag.FlagSet {
	flags := flag.NewFlagSet("serve", flag.ContinueOnError)
	defineServeFlags(flags, config.Config{}, serveFlagUsage{})
	return flags
}

func scanFlag(args []string, name, def string) string {
	return scanFlagIn(serveFlagSet(), args, name, def)
}

func scanFlagIn(flags *flag.FlagSet, args []string, name, def string) string {
	found := def
	for idx := 0; idx < len(args); idx++ {
		parsed, ok := splitFlagArg(args[idx])
		if !ok {
			break
		}
		if !parsed.inline && isBoolFlag(flags, parsed.name) {
			parsed.value = "true"
		} else if !parsed.inline {
			if idx+1 >= len(args) {
				break
			}
			idx++
			parsed.value = args[idx]
		}
		if parsed.name == name {
			found = parsed.value
		}
	}
	return found
}

func isBoolFlag(flags *flag.FlagSet, name string) bool {
	defined := flags.Lookup(name)
	if defined == nil {
		return false
	}
	boolean, ok := defined.Value.(interface{ IsBoolFlag() bool })
	return ok && boolean.IsBoolFlag()
}

type flagArg struct {
	name   string
	value  string
	inline bool
}

func splitFlagArg(arg string) (flagArg, bool) {
	if arg == "--" || len(arg) < 2 || arg[0] != '-' {
		return flagArg{}, false
	}
	trimmed := strings.TrimPrefix(strings.TrimPrefix(arg, "-"), "-")
	if trimmed == "" || trimmed[0] == '-' || trimmed[0] == '=' {
		return flagArg{}, false
	}
	name, value, inline := strings.Cut(trimmed, "=")
	return flagArg{name: name, value: value, inline: inline}, true
}

func adoptEnvFile(ctx context.Context, messages *clitext.Messages, path string, lang i18n.Language) error {
	if err := loadEnvFile(ctx, messages, path, lang); err != nil {
		return err
	}
	absolute, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	return os.Setenv(envFileVar, absolute)
}

func gatewayUnavailableLine(messages *clitext.Messages, lang i18n.Language, err error) string {
	if gateways.IsNone(err) {
		return render(messages, lang, clitext.ServeGatewayNone, clitext.Params{clitext.ParamCommand: setupCommand()})
	}
	return renderCausedLine(messages, lang, clitext.ServeGatewayUnavailable, nil, err.Error())
}
