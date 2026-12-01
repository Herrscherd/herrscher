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

	"golang.org/x/term"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/envx"
	"github.com/Herrscherd/herrscher/core/forgecreds"
	"github.com/Herrscherd/herrscher/core/host"
	"github.com/Herrscherd/herrscher/core/language"
	"github.com/Herrscherd/herrscher/core/scope"
	"github.com/Herrscherd/herrscher/platformtext"
	"github.com/Herrscherd/herrscher/plugins/terminal/tui"
)

var errNoGateway = errors.New("no gateway built")

const hubStopTimeout = 15 * time.Second

func or(first, second string) string {
	if first != "" {
		return first
	}
	return second
}

func withCompactionConfig(opts *host.Options, cfg config.Config) {
	opts.CompactPercent = cfg.CompactAt
	opts.CompactStack = cfg.CompactStack
	opts.ContextLimits = cfg.ContextLimits
}

type serveFunc func(ctx context.Context, layout host.RuntimeLayout, messages *clitext.Messages, hostMessages *host.Messages, args []string, cfg config.Config, langs language.Languages) error

func runServe(ctx context.Context, layout host.RuntimeLayout, messages *clitext.Messages, hostMessages *host.Messages, args []string, serve serveFunc) error {
	if envFile := scanFlag(args, "env-file", ""); envFile != "" {
		if err := loadServeEnvFile(messages, absolutePath(envFile)); err != nil {
			return err
		}
	}
	cfg, err := host.LoadConfig(hostMessages, scanFlag(args, "config", config.DefaultPath()))
	if err != nil {
		return hostMessages.Localize(messages, clitext.ClientLanguage(), err)
	}
	langs, err := serveLanguages(slog.Default(), cfg, args)
	if err != nil {
		return err
	}
	return serve(ctx, layout, messages, hostMessages, args, cfg, langs)
}

func loadServeEnvFile(messages *clitext.Messages, path string) error {
	if err := loadEnvFile(messages, path, clitext.ClientLanguage()); err != nil {
		return err
	}
	return exportHostEnvFile(path, true)
}

func serveDaemon(ctx context.Context, layout host.RuntimeLayout, messages *clitext.Messages, hostMessages *host.Messages, args []string, cfg config.Config, langs language.Languages) error {
	return serveWith(ctx, layout, messages, hostMessages, args, nil, cfg, langs)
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

func serveWith(ctx context.Context, layout host.RuntimeLayout, messages *clitext.Messages, hostMessages *host.Messages, args []string, open *openWindow, cfg config.Config, langs language.Languages) error {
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
	models := host.ModelDiscoveryFor(hostMessages, *parsed.state)
	instance := host.FirstIDSetting(host.IDSetting{Value: *parsed.instance, From: host.IDFromFlag}, envInstanceSetting(), configInstanceSetting(cfg))
	owner := ownerIDSetting(cfg)
	home := homeRef(cfg)

	attach := daemonAttach{runner: newAttachRunner(messages, hostMessages, slog.Default()), interactive: term.IsTerminal(int(os.Stdout.Fd()))}
	unlock, attached, err := lockOrAttach(ctx, layout, messages, hostMessages, langs.Operator, *parsed.state, instance.Value, open, attach)
	if attached || err != nil {
		return err
	}
	defer unlock()

	if skillsErr := installShippedSkills(ctx, messages, langs.Operator); skillsErr != nil {
		return skillsErr
	}

	started, err := startGateways(ctx, messages, langs.Operator)
	if err != nil {
		return err
	}
	credentials := forgecreds.New(*parsed.state)
	opts := started.hubOptions(host.Options{
		Forge:            credentials,
		Warnings:         os.Stderr,
		StatePath:        *parsed.state,
		Runtime:          layout,
		Language:         langs.Operator,
		DefaultLanguage:  langs.Default,
		Models:           models,
		DefaultCmd:       *parsed.cmd,
		HealthAddr:       *parsed.healthAddr,
		StatusChannel:    *parsed.statusChannel,
		Instance:         instance,
		InstanceFlag:     open == nil,
		Owner:            owner,
		Home:             home,
		Workspace:        cfg.Workspace,
		Source:           cfg.Source,
		RemoteCategories: remoteCategories(),
		HostCommands:     hostVerbs(),
		ConfigPath:       *parsed.config,
	})

	withCompactionConfig(&opts, cfg)

	openOnForeground(open, started.foreground)
	models.StartBackground(ctx, contracts.Default.Backends())
	return runHubForeground(ctx, messages, hostMessages, *parsed.state, started.gws, started.closers, started.foreground, opts)
}

func openOnForeground(open *openWindow, foreground contracts.Foreground) {
	if open == nil || foreground == nil {
		return
	}
	if o, ok := foreground.(foregroundOpener); ok {
		o.OpenOn(open.session, open.text)
	}
}

type daemonAttach struct {
	runner      attachRunner
	interactive bool
}

func lockOrAttach(ctx context.Context, layout host.RuntimeLayout, messages *clitext.Messages, hostMessages *host.Messages, lang i18n.Language, statePath, instanceID string, open *openWindow, attach daemonAttach) (func(), bool, error) {
	unlock, err := host.LockState(hostMessages, statePath)
	if err == nil {
		return unlock, false, nil
	}
	if attach.interactive && host.IsStateLockHeld(err) {
		var opts []tui.Option
		if open != nil {
			opts = append(opts, tui.OpenOn(open.session, open.text))
		}
		aerr := attach.runner.runAttached(ctx, layout, host.ServedInstanceID(statePath, instanceID), statePath, opts...)
		if aerr == nil {
			return nil, true, nil
		}
		fmt.Fprintln(os.Stderr, attachFailureText(messages, hostMessages, lang, aerr))
	}
	return nil, false, hostMessages.Localize(messages, lang, err)
}

func attachFailureText(messages *clitext.Messages, hostMessages *host.Messages, lang i18n.Language, err error) string {
	return render(messages, lang, clitext.ServeAttachFailed, attachFailureParams(messages, hostMessages, lang, err))
}

func attachFailureParams(cliMessages *clitext.Messages, messages *host.Messages, lang i18n.Language, err error) clitext.Params {
	return escapedParam(clitext.ParamErr, messages.Localize(cliMessages, lang, err).Error())
}

type gatewayStatus interface {
	Unconfigured() []string
	AwaitPending(ctx context.Context, window time.Duration, note func(failures []string, in time.Duration)) int
	Failures() []string
}

func gatewayNotices(ctx context.Context, hub gatewayStatus, emit func(clitext.Key, clitext.Params)) {
	for _, f := range hub.Unconfigured() {
		emit(clitext.ServeGatewaySkipped, escapedParam(clitext.ParamFailure, f))
	}
	hub.AwaitPending(ctx, host.GatewayRetryWindow, func(failures []string, wait time.Duration) {
		for _, f := range failures {
			params := escapedParam(clitext.ParamFailure, f)
			params[clitext.ParamWait] = wait.String()
			emit(clitext.ServeGatewayRetrying, params)
		}
	})
	for _, f := range hub.Failures() {
		emit(clitext.ServeGatewayUnavailable, escapedParam(clitext.ParamFailure, f))
	}
}

type startedGateways struct {
	gws        []host.Deps
	closers    []contracts.Gateway
	foreground contracts.Foreground
	extra      []contracts.Cmd
	unbuilt    []string
	failures   []string
}

func startGateways(ctx context.Context, messages *clitext.Messages, lang i18n.Language) (startedGateways, error) {
	hub, err := host.BuildHub(ctx, contracts.Default.Gateways(), os.Getenv)
	if err != nil {
		return startedGateways{}, err
	}
	gatewayNotices(ctx, hub, func(key clitext.Key, params clitext.Params) {
		fmt.Fprintln(os.Stderr, render(messages, lang, key, params))
	})
	return startedFrom(messages, hub, lang)
}

func startedFrom(messages *clitext.Messages, hub *host.GatewayHub, lang i18n.Language) (startedGateways, error) {
	raw, unbuilt := hubGateways(hub)
	gws, closers, foreground, extra, err := bindGateways(messages, raw, lang)
	if err != nil {
		return startedGateways{}, err
	}
	return startedGateways{gws: gws, closers: closers, foreground: foreground, extra: extra, unbuilt: unbuilt, failures: hub.Failures()}, nil
}

func (started startedGateways) hubOptions(opts host.Options) host.Options {
	opts.ForegroundBound = started.foreground != nil
	opts.UnbuiltGateways = started.unbuilt
	opts.GatewayFailures = started.failures
	opts.GatewayKinds = registeredGatewayKinds()
	opts.ContributedCommands = started.extra
	return opts
}

func hubGateways(hub *host.GatewayHub) ([]host.Deps, []string) {
	var sets []host.Deps
	for _, kind := range hub.Kinds() {
		if set, ok := hub.Get(kind); ok {
			sets = append(sets, set)
		}
	}
	return sets, hub.PendingKinds()
}

func runHubForeground(ctx context.Context, messages *clitext.Messages, hostMessages *host.Messages, statePath string, gws []host.Deps, closers []contracts.Gateway, foreground contracts.Foreground, opts host.Options) error {
	if foreground == nil || !term.IsTerminal(int(os.Stdout.Fd())) {
		return runHub(ctx, messages, hostMessages, gws, closers, opts)
	}
	if restore, rerr := redirectStderrCapped(filepath.Join(filepath.Dir(statePath), "serve.log"), maxLogFileBytes); rerr == nil {
		defer func() {
			if err := restore(); err != nil {
				slog.Error("restore stderr", "err", err)
			}
		}()
	}
	hubCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	return superviseForeground(hubCtx, messages, cancel, foreground, func(ctx context.Context) error {
		return runHub(ctx, messages, hostMessages, gws, closers, opts)
	})
}

func superviseForeground(ctx context.Context, messages *clitext.Messages, cancel context.CancelFunc, foreground contracts.Foreground, hub func(context.Context) error) error {
	hubDone := make(chan error, 1)
	go func() {
		err := hub(ctx)
		cancel()
		hubDone <- err
	}()
	foregroundErr := foreground.RunForeground(ctx, cancel)
	cancel()
	select {
	case err := <-hubDone:
		if err != nil && !errors.Is(err, context.Canceled) {
			slog.Error("hub stopped", "err", err)
			return errors.Join(foregroundErr, renderError(messages, clitext.ClientLanguage(), err, clitext.ServeHubStopped, clitext.Params{clitext.ParamErr: err.Error()}))
		}
	case <-time.After(hubStopTimeout):
		slog.Error("hub did not stop in time", "timeout", hubStopTimeout)
	}
	return foregroundErr
}

func runHub(ctx context.Context, messages *clitext.Messages, hostMessages *host.Messages, gws []host.Deps, closers []contracts.Gateway, opts host.Options) error {
	return host.RunHub(ctx, messages, hostMessages, gws, closers, opts)
}

func bindGateways(messages *clitext.Messages, sets []host.Deps, lang i18n.Language) ([]host.Deps, []contracts.Gateway, contracts.Foreground, []contracts.Cmd, error) {
	extra, err := host.CollectCommands(sets)
	if err != nil {
		return nil, nil, nil, nil, renderError(messages, lang, err, clitext.ServeGatewayCommands, clitext.Params{clitext.ParamErr: err.Error()})
	}
	var foreground contracts.Foreground
	gws := make([]host.Deps, 0, len(sets))
	closers := make([]contracts.Gateway, 0, len(sets))
	for _, set := range sets {
		if f, ok := set.Gateway.(contracts.Foreground); ok && foreground == nil {
			foreground = f
		}
		closers = append(closers, set.Gateway)
		set.Gateway = contracts.Degrade(set.Gateway)
		gws = append(gws, set)
	}
	return gws, closers, foreground, extra, nil
}

func loadOperator(messages *clitext.Messages, hostMessages *host.Messages) (config.Config, language.Languages, error) {
	cfg, err := host.LoadConfig(hostMessages, config.DefaultPath())
	if err != nil {
		return config.Config{}, language.Languages{}, hostMessages.Localize(messages, clitext.ClientLanguage(), err)
	}
	langs, err := prepareLanguages(slog.Default(), cfg, host.DefaultStatePath())
	return cfg, langs, err
}

type stateAccess int

const (
	stateShared stateAccess = iota
	stateOwned
	stateOwnedWithoutMigration
)

func newOperatorRegistry(ctx context.Context, layout host.RuntimeLayout, messages *clitext.Messages, hostMessages *host.Messages, cfg config.Config, lang i18n.Language, access stateAccess) (*cli.Registry, error) {
	built, err := buildGateways(ctx, messages, lang)
	if err != nil {
		return nil, err
	}
	home := homeRef(cfg)
	instance := host.FirstIDSetting(envInstanceSetting(), configInstanceSetting(cfg))
	owner := ownerIDSetting(cfg)
	opts := host.Options{
		Forge:                  forgecreds.New(host.DefaultStatePath()),
		Warnings:               os.Stderr,
		Runtime:                layout,
		StatePath:              host.DefaultStatePath(),
		DefaultCmd:             or(cfg.Cmd, "claude"),
		Instance:               instance,
		Owner:                  owner,
		Home:                   home,
		Workspace:              cfg.Workspace,
		Source:                 cfg.Source,
		OwnsState:              access != stateShared,
		LeavesMigrationToServe: access == stateOwnedWithoutMigration,
		GatewayFailures:        built.failures,
		GatewayKinds:           registeredGatewayKinds(),
	}
	withCompactionConfig(&opts, cfg)
	return host.NewRegistry(ctx, messages, hostMessages, built.sets, opts)
}

func runRegistryVerb(ctx context.Context, layout host.RuntimeLayout, messages *clitext.Messages, hostMessages *host.Messages, verb string, args []string) error {
	cfg, langs, err := loadOperator(messages, hostMessages)
	if err != nil {
		return err
	}
	reg, err := newOperatorRegistry(ctx, layout, messages, hostMessages, cfg, langs.Client, stateShared)
	if err != nil {
		return err
	}
	return dispatchAndPrint(ctx, messages, reg, append([]string{verb}, args...), langs.Client)
}

func runStateLockedVerb(ctx context.Context, layout host.RuntimeLayout, messages *clitext.Messages, hostMessages *host.Messages, verb string, args []string) error {
	cfg, langs, err := loadOperator(messages, hostMessages)
	if err != nil {
		return err
	}
	unlock, lockErr := host.LockState(hostMessages, host.DefaultStatePath())
	if lockErr != nil && !host.IsStateLockHeld(lockErr) {
		return hostMessages.Localize(messages, langs.Client, lockErr)
	}
	access := stateShared
	if lockErr == nil {
		defer unlock()
		access = stateOwnedWithoutMigration
	}
	reg, err := newOperatorRegistry(ctx, layout, messages, hostMessages, cfg, langs.Client, access)
	if err != nil {
		return err
	}
	return dispatchAndPrint(ctx, messages, reg, append([]string{verb}, args...), langs.Client)
}

func dispatchAndPrint(ctx context.Context, messages *clitext.Messages, reg verbDispatcher, argv []string, lang i18n.Language) error {
	res, dispatchErr := reg.Dispatch(ctx, argv)
	out, err := cli.Render(messages, res, dispatchErr, lang)
	if err != nil {
		return err
	}
	if out != "" {
		return writeCLIText(os.Stdout, out)
	}
	return nil
}

const promptTimeout = 30 * time.Minute

type verbDispatcher interface {
	Dispatch(context.Context, []string) (contracts.Result, error)
}

func runPrompt(ctx context.Context, layout host.RuntimeLayout, messages *clitext.Messages, hostMessages *host.Messages, task task) error {
	name := sessionNameFor(task.Text)
	if task.printsTo(term.IsTerminal(int(os.Stdout.Fd())) && hasTerminalGateway()) {
		cfg, langs, err := loadOperator(messages, hostMessages)
		if err != nil {
			return err
		}
		reg, err := newPromptRegistry(ctx, layout, messages, hostMessages, cfg, langs.Client)
		if err != nil {
			return err
		}
		return runPromptWith(ctx, messages, reg, name, task.Text, langs.Client, os.Stdout, os.Stderr)
	}
	return runPromptWindow(ctx, layout, messages, hostMessages, name, task.Text)
}

func newPromptRegistry(ctx context.Context, layout host.RuntimeLayout, messages *clitext.Messages, hostMessages *host.Messages, cfg config.Config, lang i18n.Language) (*cli.Registry, error) {
	unlock, lockErr := host.LockState(hostMessages, host.DefaultStatePath())
	if lockErr != nil && !host.IsStateLockHeld(lockErr) {
		return nil, hostMessages.Localize(messages, lang, lockErr)
	}
	if lockErr != nil {
		return newOperatorRegistry(ctx, layout, messages, hostMessages, cfg, lang, stateShared)
	}
	defer unlock()
	return newOperatorRegistry(ctx, layout, messages, hostMessages, cfg, lang, stateOwned)
}

func createTaskSession(ctx context.Context, name string) []string {
	return append([]string{verbSession, "create", argName, name, "--terminal_only"},
		scope.LaunchFromEnv(ctx).Args()...)
}

func runPromptWindow(ctx context.Context, layout host.RuntimeLayout, messages *clitext.Messages, hostMessages *host.Messages, name, text string) error {
	lang := clitext.ClientLanguage()
	statePath := host.DefaultStatePath()
	unlock, lerr := host.LockState(hostMessages, statePath)
	if lerr != nil && !host.IsStateLockHeld(lerr) {
		return hostMessages.Localize(messages, lang, lerr)
	}
	if lerr != nil {
		instance := host.ServedInstanceID(statePath, "")
		if _, err := host.DaemonDispatch(ctx, hostMessages, layout, instance, createTaskSession(ctx, name)); err != nil {
			return hostMessages.Localize(messages, lang, err)
		}
		fmt.Fprintln(os.Stderr, render(messages, lang, clitext.ServeSessionStarted, clitext.Params{clitext.ParamName: name}))
		return newAttachRunner(messages, hostMessages, slog.Default()).runAttached(ctx, layout, instance, statePath, tui.OpenOn(name, text))
	}
	cfg, langs, err := loadOperator(messages, hostMessages)
	if err != nil {
		unlock()
		return err
	}
	reg, err := newOperatorRegistry(ctx, layout, messages, hostMessages, cfg, langs.Client, stateOwned)
	unlock()
	if err != nil {
		return err
	}
	if _, err := reg.Dispatch(ctx, createTaskSession(ctx, name)); err != nil {
		return err
	}
	fmt.Fprintln(os.Stderr, render(messages, lang, clitext.ServeSessionStarted, clitext.Params{clitext.ParamName: name}))
	return serveWith(ctx, layout, messages, hostMessages, nil, &openWindow{session: name, text: text}, cfg, langs)
}

type openWindow struct {
	session string
	text    string
}

type foregroundOpener interface {
	OpenOn(session, text string)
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
	if err != nil {
		if partial := cli.PartialOutputOf(err); partial != "" {
			if werr := writeCLIText(stdout, partial); werr != nil {
				return werr
			}
		}
		localized := cli.Localize(messages, err, lang)
		return renderError(messages, lang, localized, clitext.ServeSessionFailed, clitext.Params{clitext.ParamName: name, clitext.ParamErr: localized.Error()})
	}
	reply, err := cli.Text(res, lang)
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

func forwardUnknownVerb(ctx context.Context, layout host.RuntimeLayout, hostMessages *host.Messages, argv []string) (string, bool, error) {
	return forwardWithin(ctx, forwardTimeout, layout, hostMessages, argv)
}

func forwardWithin(ctx context.Context, timeout time.Duration, layout host.RuntimeLayout, hostMessages *host.Messages, argv []string) (string, bool, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	return host.ForwardToDaemon(ctx, hostMessages, layout, host.DefaultStatePath(), configuredInstanceID(), argv)
}

func configuredInstanceID() string {
	instance := envx.Get("INSTANCE_ID")
	if instance == "" {
		cfg, err := config.Load(config.DefaultPath())
		clitext.ReportConfigError(os.Stderr, err)
		if err == nil {
			instance = cfg.Instance
		}
	}
	return instance
}

type builtGateways struct {
	sets     []host.Deps
	failures []string
}

func buildGateways(ctx context.Context, messages *clitext.Messages, lang i18n.Language) (builtGateways, error) {
	hub, err := host.BuildHub(ctx, contracts.Default.Gateways(), os.Getenv)
	if err != nil {
		return builtGateways{}, err
	}
	sets, _ := hubGateways(hub)
	if len(sets) == 0 {
		return builtGateways{}, renderError(messages, lang, errNoGateway, clitext.ServeNoGateway, nil)
	}
	return builtGateways{sets: sets, failures: append(hub.Failures(), hub.Unconfigured()...)}, nil
}

func registeredGatewayKinds() []string {
	plugins := contracts.Default.Gateways()
	kinds := make([]string, 0, len(plugins))
	for idx := range plugins {
		kinds = append(kinds, plugins[idx].Manifest.Kind)
	}
	return kinds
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
	config, state, cmd, healthAddr, statusChannel, instance *string
}

func defineServeFlags(flags *flag.FlagSet, cfg config.Config, usage serveFlagUsage) serveFlagValues {
	flags.String("env-file", "", usage.envFile)
	return serveFlagValues{
		config:        flags.String("config", config.DefaultPath(), usage.config),
		state:         flags.String("state", host.DefaultStatePath(), usage.state),
		cmd:           flags.String("cmd", or(cfg.Cmd, "claude"), usage.cmd),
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
