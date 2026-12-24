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
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/envx"
	"github.com/Herrscherd/herrscher/core/host"
	"github.com/Herrscherd/herrscher/core/language"
	"github.com/Herrscherd/herrscher/core/scope"
	"github.com/Herrscherd/herrscher/platformtext"
)

func withCompactionConfig(opts *host.Options, cfg config.Config) {
	opts.CompactPercent = cfg.CompactAt
	opts.CompactStack = cfg.CompactStack
	opts.ContextLimits = cfg.ContextLimits
}

type serveFunc func(ctx context.Context, layout host.RuntimeLayout, messages *clitext.Messages, hostMessages *clitext.Messages, args []string, cfg config.Config, langs language.Languages) error

func runServe(ctx context.Context, layout host.RuntimeLayout, messages *clitext.Messages, hostMessages *clitext.Messages, args []string, serve serveFunc) error {
	cfg, err := host.LoadConfig(hostMessages, scanFlag(args, "config", config.DefaultPath()))
	if err != nil {
		return host.LocalizeError(messages, clitext.ClientLanguage(), err)
	}
	langs, err := serveLanguages(slog.Default(), cfg, args)
	if err != nil {
		return err
	}
	return serve(ctx, layout, messages, hostMessages, args, cfg, langs)
}

func serveDaemon(ctx context.Context, layout host.RuntimeLayout, messages *clitext.Messages, hostMessages *clitext.Messages, args []string, cfg config.Config, langs language.Languages) error {
	return serveWith(ctx, layout, messages, hostMessages, args, cfg, langs)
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

func serveWith(ctx context.Context, layout host.RuntimeLayout, messages *clitext.Messages, hostMessages *clitext.Messages, args []string, cfg config.Config, langs language.Languages) error {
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
	defaultCmd, err := defaultCommand(messages, hostMessages, langs.Operator, *parsed.cmd)
	if err != nil {
		return err
	}
	models := host.ModelDiscoveryFor(hostMessages, *parsed.state)
	instance := host.FirstIDSetting(host.IDSetting{Value: *parsed.instance, From: host.IDFromFlag}, envInstanceSetting(), configInstanceSetting(cfg))
	owner := ownerIDSetting(cfg)
	home := homeRef(cfg)

	unlock, err := host.LockState(hostMessages, *parsed.state)
	if err != nil {
		return host.LocalizeError(messages, langs.Operator, err)
	}
	defer unlock()

	if skillsErr := installShippedSkills(ctx, messages, langs.Operator); skillsErr != nil {
		return skillsErr
	}

	started, err := startGateways(ctx, messages, langs.Operator)
	if err != nil {
		return err
	}
	opts := started.hubOptions(host.Options{
		Warnings:         os.Stderr,
		StatePath:        *parsed.state,
		Runtime:          layout,
		Language:         langs.Operator,
		DefaultLanguage:  langs.Default,
		Models:           models,
		DefaultCmd:       defaultCmd,
		HealthAddr:       *parsed.healthAddr,
		StatusChannel:    *parsed.statusChannel,
		Instance:         instance,
		InstanceFlag:     true,
		Owner:            owner,
		Home:             home,
		Workspace:        cfg.Workspace,
		Source:           cfg.Source,
		RemoteCategories: remoteCategories(),
		ConfigPath:       *parsed.config,
	})

	withCompactionConfig(&opts, cfg)

	if listErr := models.EnsureListed(ctx, contracts.Default.Backends()); listErr != nil {
		slog.Warn("no model listed yet", "err", listErr)
	}
	stopModels := models.Start(ctx, contracts.Default.Backends())
	defer stopModels()
	restoreLog, err := captureDaemonLog(*parsed.state)
	if err != nil {
		return err
	}
	defer func() {
		if restoreErr := restoreLog(); restoreErr != nil {
			slog.Error("restore stderr", "err", restoreErr)
		}
	}()
	return runHub(ctx, messages, hostMessages, started.gws, started.closers, opts)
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
	hub.AwaitPending(ctx, host.GatewayRetryWindow, func(failures []string, wait time.Duration) {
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
	closers  []contracts.Gateway
	families []host.ContributedFamily
	refusals error
	live     func() []host.Deps
}

func startGateways(ctx context.Context, messages *clitext.Messages, lang i18n.Language) (startedGateways, error) {
	return startGatewaysWith(ctx, messages, lang, os.Stderr, buildConfiguredHub)
}

func buildConfiguredHub(ctx context.Context) (*host.GatewayHub, error) {
	return host.BuildHub(ctx, contracts.Default.Gateways(), os.Getenv)
}

func reportGatewayLine(stderr io.Writer, line string) {
	if _, err := fmt.Fprintln(stderr, line); err != nil {
		slog.Warn("write gateway notice", "err", err)
	}
}

func startGatewaysWith(ctx context.Context, messages *clitext.Messages, lang i18n.Language, stderr io.Writer, buildHub func(context.Context) (*host.GatewayHub, error)) (startedGateways, error) {
	hub, err := buildHub(ctx)
	if err != nil {
		reportGatewayLine(stderr, gatewayUnavailableLine(messages, lang, err))
		return startedGateways{live: func() []host.Deps { return nil }}, nil
	}
	gatewayNotices(ctx, hub, func(key clitext.Key, params clitext.Params, cause string) {
		reportGatewayLine(stderr, renderCausedLine(messages, lang, key, params, cause))
	})
	return startedFrom(hub)
}

func startedFrom(hub *host.GatewayHub) (startedGateways, error) {
	raw := hubGateways(hub)
	gws, closers, families, refusals := bindGateways(raw)
	return startedGateways{gws: gws, closers: closers, families: families, refusals: refusals, live: liveGateways(hub)}, nil
}

func (started startedGateways) hubOptions(opts host.Options) host.Options {
	opts.ContributedFamilies = started.families
	opts.ContributedRefusals = started.refusals
	opts.LiveGateways = started.live
	return opts
}

func liveGateways(hub *host.GatewayHub) func() []host.Deps {
	return func() []host.Deps {
		sets := hubGateways(hub)
		for idx := range sets {
			sets[idx].Gateway = contracts.Degrade(sets[idx].Gateway)
		}
		return sets
	}
}

func hubGateways(hub *host.GatewayHub) []host.Deps {
	var sets []host.Deps
	for _, kind := range hub.Kinds() {
		if set, ok := hub.Get(kind); ok {
			sets = append(sets, set)
		}
	}
	return sets
}

func runHub(ctx context.Context, messages *clitext.Messages, hostMessages *clitext.Messages, gws []host.Deps, closers []contracts.Gateway, opts host.Options) error {
	return host.RunHub(ctx, messages, hostMessages, gws, closers, opts)
}

func bindGateways(sets []host.Deps) ([]host.Deps, []contracts.Gateway, []host.ContributedFamily, error) {
	families, refusals := host.CollectCommands(sets)
	gws := make([]host.Deps, 0, len(sets))
	closers := make([]contracts.Gateway, 0, len(sets))
	for _, set := range sets {
		closers = append(closers, set.Gateway)
		set.Gateway = contracts.Degrade(set.Gateway)
		gws = append(gws, set)
	}
	return gws, closers, families, refusals
}

func loadOperator(messages *clitext.Messages, hostMessages *clitext.Messages) (config.Config, language.Languages, error) {
	cfg, err := host.LoadConfig(hostMessages, config.DefaultPath())
	if err != nil {
		return config.Config{}, language.Languages{}, host.LocalizeError(messages, clitext.ClientLanguage(), err)
	}
	langs, err := prepareLanguages(slog.Default(), cfg, host.DefaultStatePath())
	return cfg, langs, err
}

func defaultCommand(messages *clitext.Messages, hostMessages *clitext.Messages, lang i18n.Language, configured string) (string, error) {
	command, err := host.DefaultCommand(configured, host.PreferredBackend(os.Getenv), contracts.Default.Backends())
	if err != nil {
		return "", host.LocalizeError(messages, lang, err)
	}
	return command, nil
}

func newOperatorRegistry(ctx context.Context, layout host.RuntimeLayout, messages *clitext.Messages, hostMessages *clitext.Messages, cfg config.Config, lang i18n.Language, ownsState bool) (*cli.Registry, error) {
	defaultCmd, err := defaultCommand(messages, hostMessages, lang, cfg.Cmd)
	if err != nil {
		return nil, err
	}
	built := buildGateways(ctx)
	home := homeRef(cfg)
	instance := host.FirstIDSetting(envInstanceSetting(), configInstanceSetting(cfg))
	owner := ownerIDSetting(cfg)
	opts := host.Options{
		Warnings:   os.Stderr,
		Runtime:    layout,
		StatePath:  host.DefaultStatePath(),
		DefaultCmd: defaultCmd,
		Instance:   instance,
		Owner:      owner,
		Home:       home,
		Workspace:  cfg.Workspace,
		Source:     cfg.Source,
		OwnsState:  ownsState,
		Language:   lang,
	}
	withCompactionConfig(&opts, cfg)
	return host.NewRegistry(ctx, messages, hostMessages, built.sets, opts)
}

func runRegistryVerb(ctx context.Context, layout host.RuntimeLayout, messages *clitext.Messages, hostMessages *clitext.Messages, verb string, args []string) error {
	cfg, langs, err := loadOperator(messages, hostMessages)
	if err != nil {
		return err
	}
	reg, err := newOperatorRegistry(ctx, layout, messages, hostMessages, cfg, langs.Client, false)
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

func runPrompt(ctx context.Context, layout host.RuntimeLayout, messages *clitext.Messages, hostMessages *clitext.Messages, task task) error {
	name := sessionNameFor(task.Text)
	cfg, langs, err := loadOperator(messages, hostMessages)
	if err != nil {
		return err
	}
	reg, err := newPromptRegistry(ctx, layout, messages, hostMessages, cfg, langs.Client)
	if err != nil {
		return err
	}
	return runPromptWith(host.WithLocalOperator(ctx), messages, reg, name, task.Text, langs.Client, os.Stdout, os.Stderr)
}

func newPromptRegistry(ctx context.Context, layout host.RuntimeLayout, messages *clitext.Messages, hostMessages *clitext.Messages, cfg config.Config, lang i18n.Language) (*cli.Registry, error) {
	unlock, lockErr := host.LockState(hostMessages, host.DefaultStatePath())
	if lockErr != nil && !host.IsStateLockHeld(lockErr) {
		return nil, host.LocalizeError(messages, lang, lockErr)
	}
	if lockErr != nil {
		return newOperatorRegistry(ctx, layout, messages, hostMessages, cfg, lang, false)
	}
	defer unlock()
	return newOperatorRegistry(ctx, layout, messages, hostMessages, cfg, lang, true)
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

func forwardUnknownVerb(ctx context.Context, layout host.RuntimeLayout, hostMessages *clitext.Messages, argv []string) (string, bool, error) {
	return forwardWithin(ctx, forwardTimeout, layout, hostMessages, argv)
}

func forwardWithin(ctx context.Context, timeout time.Duration, layout host.RuntimeLayout, hostMessages *clitext.Messages, argv []string) (string, bool, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	return host.ForwardToDaemon(ctx, hostMessages, layout, host.DefaultStatePath(), configuredInstanceID(), argv)
}

func configuredInstanceID() string {
	instance := envx.Get("INSTANCE_ID")
	if instance == "" {
		cfg, err := config.Load(config.DefaultPath())
		if err == nil {
			instance = cfg.Instance
		}
	}
	return instance
}

type builtGateways struct {
	sets []host.Deps
}

func buildGateways(ctx context.Context) builtGateways {
	hub, err := host.BuildHub(ctx, contracts.Default.Gateways(), os.Getenv)
	if err != nil {
		return builtGateways{}
	}
	return builtGateways{sets: hubGateways(hub)}
}

func envInstanceSetting() host.IDSetting {
	return host.IDSetting{Value: envx.Get("INSTANCE_ID"), From: host.IDFromEnv}
}

func configInstanceSetting(cfg config.Config) host.IDSetting {
	return host.IDSetting{Value: cfg.Instance, From: host.IDFromConfig}
}

func ownerIDSetting(cfg config.Config) host.IDSetting {
	return host.FirstIDSetting(host.IDSetting{Value: envx.Get("OWNER_ID"), From: host.IDFromEnv}, host.IDSetting{Value: cfg.Owner, From: host.IDFromConfig})
}

func stateFlagPath(args []string) string {
	return scanFlag(args, "state", host.DefaultStatePath())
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
		state:         flags.String("state", host.DefaultStatePath(), usage.state),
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
	if host.IsNoGateway(err) {
		return render(messages, lang, clitext.ServeGatewayNone, clitext.Params{clitext.ParamCommand: setupCommand()})
	}
	return renderCausedLine(messages, lang, clitext.ServeGatewayUnavailable, nil, err.Error())
}
