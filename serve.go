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
	"github.com/Herrscherd/herrscher/core/attach"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/envx"
	"github.com/Herrscherd/herrscher/core/host"
	"github.com/Herrscherd/herrscher/core/language"
	"github.com/Herrscherd/herrscher/core/scope"
	"github.com/Herrscherd/herrscher/platformtext"
)

var errNoGateway = errors.New("no gateway built")

const hubStopTimeout = 15 * time.Second

func withCompactionConfig(opts *host.Options, cfg config.Config) {
	opts.CompactPercent = cfg.CompactAt
	opts.CompactStack = cfg.CompactStack
	opts.ContextLimits = cfg.ContextLimits
}

type serveFunc func(ctx context.Context, layout host.RuntimeLayout, messages *clitext.Messages, hostMessages *host.Messages, args []string, cfg config.Config, langs language.Languages) error

func runServe(ctx context.Context, layout host.RuntimeLayout, messages *clitext.Messages, hostMessages *host.Messages, args []string, serve serveFunc) error {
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

func serveWith(ctx context.Context, layout host.RuntimeLayout, messages *clitext.Messages, hostMessages *host.Messages, args []string, open *attach.Window, cfg config.Config, langs language.Languages) error {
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

	attachment := daemonAttach{frontend: currentFrontend(), interactive: term.IsTerminal(int(os.Stdout.Fd()))}
	unlock, attached, err := lockOrAttach(ctx, layout, messages, hostMessages, langs.Operator, *parsed.state, instance.Value, open, attachment)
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

func openOnForeground(open *attach.Window, foreground contracts.Foreground) {
	if open == nil || foreground == nil {
		return
	}
	if o, ok := foreground.(foregroundOpener); ok {
		o.OpenOn(open.Session, open.Text)
	}
}

func currentFrontend() attach.Frontend {
	frontend, err := attach.Current()
	if err != nil {
		return nil
	}
	return frontend
}

type daemonAttach struct {
	frontend    attach.Frontend
	interactive bool
}

func lockOrAttach(ctx context.Context, layout host.RuntimeLayout, messages *clitext.Messages, hostMessages *host.Messages, lang i18n.Language, statePath, instanceID string, open *attach.Window, attachment daemonAttach) (func(), bool, error) {
	unlock, err := host.LockState(hostMessages, statePath)
	if err == nil {
		return unlock, false, nil
	}
	if attachment.interactive && attachment.frontend != nil && host.IsStateLockHeld(err) {
		served, stateErr := host.ServedInstanceID(statePath, instanceID)
		if stateErr != nil {
			return nil, false, hostMessages.Localize(messages, lang, stateErr)
		}
		req := attach.Request{Layout: layout, Instance: served, Messages: messages, HostMessages: hostMessages, Log: slog.Default(), Window: open}
		aerr := runAttached(ctx, attachment.frontend, req, statePath)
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
	Refused() []string
}

func gatewayNotices(ctx context.Context, hub gatewayStatus, emit func(clitext.Key, clitext.Params)) {
	for _, f := range hub.Unconfigured() {
		emit(clitext.ServeGatewaySkipped, escapedParam(clitext.ParamFailure, f))
	}
	for _, kind := range hub.Refused() {
		emit(clitext.ServeGatewayRefused, escapedParam(clitext.ParamKind, kind))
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
	live       func() []host.Deps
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
	raw := hubGateways(hub)
	gws, closers, foreground, extra, err := bindGateways(messages, raw, lang)
	if err != nil {
		return startedGateways{}, err
	}
	return startedGateways{gws: gws, closers: closers, foreground: foreground, extra: extra, live: liveGateways(hub)}, nil
}

func (started startedGateways) hubOptions(opts host.Options) host.Options {
	opts.ForegroundBound = started.foreground != nil
	opts.ContributedCommands = started.extra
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

func defaultCommand(messages *clitext.Messages, hostMessages *host.Messages, lang i18n.Language, configured string) (string, error) {
	command, err := host.DefaultCommand(configured, host.PreferredBackend(os.Getenv), contracts.Default.Backends())
	if err != nil {
		return "", hostMessages.Localize(messages, lang, err)
	}
	return command, nil
}

func newOperatorRegistry(ctx context.Context, layout host.RuntimeLayout, messages *clitext.Messages, hostMessages *host.Messages, cfg config.Config, lang i18n.Language, ownsState bool) (*cli.Registry, error) {
	defaultCmd, err := defaultCommand(messages, hostMessages, lang, cfg.Cmd)
	if err != nil {
		return nil, err
	}
	built, err := buildGateways(ctx, messages, lang)
	if err != nil {
		return nil, err
	}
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
	}
	withCompactionConfig(&opts, cfg)
	return host.NewRegistry(ctx, messages, hostMessages, built.sets, opts)
}

func runRegistryVerb(ctx context.Context, layout host.RuntimeLayout, messages *clitext.Messages, hostMessages *host.Messages, verb string, args []string) error {
	cfg, langs, err := loadOperator(messages, hostMessages)
	if err != nil {
		return err
	}
	reg, err := newOperatorRegistry(ctx, layout, messages, hostMessages, cfg, langs.Client, false)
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
	if task.printsTo(term.IsTerminal(int(os.Stdout.Fd())) && hasAttachedFrontend()) {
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
		return newOperatorRegistry(ctx, layout, messages, hostMessages, cfg, lang, false)
	}
	defer unlock()
	return newOperatorRegistry(ctx, layout, messages, hostMessages, cfg, lang, true)
}

func createTaskSession(ctx context.Context, name string) []string {
	return append([]string{verbSession, "create", argName, name, "--terminal-only"},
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
		instance, stateErr := host.ServedInstanceID(statePath, "")
		if stateErr != nil {
			return hostMessages.Localize(messages, lang, stateErr)
		}
		if _, err := host.DaemonDispatch(ctx, hostMessages, layout, instance, createTaskSession(ctx, name)); err != nil {
			return hostMessages.Localize(messages, lang, err)
		}
		fmt.Fprintln(os.Stderr, render(messages, lang, clitext.ServeSessionStarted, clitext.Params{clitext.ParamName: name}))
		frontend, frontendErr := attach.Current()
		if frontendErr != nil {
			return frontendErr
		}
		req := attach.Request{Layout: layout, Instance: instance, Messages: messages, HostMessages: hostMessages, Log: slog.Default(), Window: &attach.Window{Session: name, Text: text}}
		return runAttached(ctx, frontend, req, statePath)
	}
	cfg, langs, err := loadOperator(messages, hostMessages)
	if err != nil {
		unlock()
		return err
	}
	reg, err := newOperatorRegistry(ctx, layout, messages, hostMessages, cfg, langs.Client, true)
	unlock()
	if err != nil {
		return err
	}
	if _, err := reg.Dispatch(ctx, createTaskSession(ctx, name)); err != nil {
		return err
	}
	fmt.Fprintln(os.Stderr, render(messages, lang, clitext.ServeSessionStarted, clitext.Params{clitext.ParamName: name}))
	return serveWith(ctx, layout, messages, hostMessages, nil, &attach.Window{Session: name, Text: text}, cfg, langs)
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
		if err == nil {
			instance = cfg.Instance
		}
	}
	return instance
}

type builtGateways struct {
	sets []host.Deps
}

func buildGateways(ctx context.Context, messages *clitext.Messages, lang i18n.Language) (builtGateways, error) {
	hub, err := host.BuildHub(ctx, contracts.Default.Gateways(), os.Getenv)
	if err != nil {
		return builtGateways{}, err
	}
	sets := hubGateways(hub)
	if len(sets) == 0 {
		return builtGateways{}, renderError(messages, lang, errNoGateway, clitext.ServeNoGateway, nil)
	}
	return builtGateways{sets: sets}, nil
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
