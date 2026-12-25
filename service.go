package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"strconv"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/host"
	"github.com/Herrscherd/herrscher/core/service"
	"github.com/Herrscherd/herrscher/core/service/servicecmd"
)

var (
	errServiceUsage       = errors.New("service usage")
	errUnknownSubcommand  = errors.New("unknown subcommand")
	errUnexpectedArgument = errors.New("unexpected argument")
)

func runService(ctx context.Context, messages *clitext.Messages, args []string) error {
	lang := clitext.ClientLanguage()
	if len(args) == 0 {
		return serviceUsageError(messages, lang)
	}
	sub := args[0]
	if !slices.Contains(serviceSubcommands(), sub) {
		return unknownSubcommand(messages, lang, sub)
	}

	cfg, err := host.ServiceConfig(messages)
	if err != nil {
		return err
	}
	if sub == cmdRestart {
		if restartErr := service.Restart(ctx, messages, cfg); restartErr != nil {
			return restartErr
		}
		fmt.Fprintln(os.Stderr, render(messages, lang, clitext.ServiceRestarted, nil))
		return nil
	}

	input, err := servicecmd.ParseLocal(messages, sub, args[1:])
	if err != nil {
		return err
	}
	if sub == cmdUpdate {
		return runServiceUpdate(ctx, messages, cfg, input)
	}
	if len(input.Rest) > 0 {
		return unexpectedArgument(messages, lang, sub, input.Rest[0])
	}
	cfg = serviceConfigWithFlags(cfg, input)

	switch sub {
	case cmdInstall:
		cfg.DefaultCmd = input.Get(servicecmd.ParamCmd)
		return service.Install(ctx, messages, cfg)
	case cmdUninstall:
		if err := service.Uninstall(ctx, messages, cfg); err != nil {
			return err
		}
		fmt.Fprintln(os.Stderr, render(messages, lang, clitext.ServiceRemoved, nil))
		return nil
	case cmdStatus:
		return service.Status(ctx, messages, cfg)
	default:
		return unknownSubcommand(messages, lang, sub)
	}
}

func serviceConfigWithFlags(cfg service.Config, input contracts.Input) service.Config {
	if healthAddr := input.Get(servicecmd.ParamHealthAddr); healthAddr != "" {
		cfg.HealthAddr = healthAddr
	}
	if envFile := input.Get(servicecmd.ParamEnvFile); envFile != "" {
		cfg.EnvFile = envFile
	}
	return cfg
}

func serviceSubcommands() []string {
	return []string{cmdInstall, cmdUninstall, cmdStatus, cmdRestart, cmdUpdate}
}

func serviceUsageError(messages *clitext.Messages, lang i18n.Language) error {
	return messages.Failure(lang, errServiceUsage, clitext.ServiceUsage, serviceUsageParams())
}

func serviceUsageParams() clitext.Params {
	return clitext.Params{clitext.ParamSubcommands: clitext.Pipes(serviceSubcommands())}
}

func unknownSubcommand(messages *clitext.Messages, lang i18n.Language, sub string) error {
	return messages.Failure(lang, errUnknownSubcommand, clitext.ServiceUnknownSubcommand, clitext.Params{clitext.ParamName: strconv.Quote(sub), clitext.ParamSubcommands: clitext.Pipes(serviceSubcommands())})
}

func unexpectedArgument(messages *clitext.Messages, lang i18n.Language, sub, arg string) error {
	return messages.Failure(lang, errUnexpectedArgument, clitext.ServiceUnexpectedArgument, clitext.Params{
		clitext.ParamVerb:  sub,
		clitext.ParamArg:   strconv.Quote(arg),
		clitext.ParamUsage: render(messages, lang, clitext.ServiceUsage, serviceUsageParams()),
	})
}

func runServiceUpdate(ctx context.Context, messages *clitext.Messages, cfg service.Config, input contracts.Input) error {
	lang := clitext.ClientLanguage()
	if len(input.Rest) > 0 {
		return messages.Failure(lang, errUnexpectedArgument, clitext.ServiceUpdateUnexpectedArg, clitext.Params{clitext.ParamArg: strconv.Quote(input.Rest[0])})
	}
	source := input.Get(servicecmd.ParamSource)
	if source == "" {
		cwd, err := os.Getwd()
		if err != nil {
			return err
		}
		source = cwd
	}
	if installed, ok := service.InstalledBinPath(cfg); ok && installed != cfg.BinPath {
		fmt.Fprintln(os.Stderr, render(messages, lang, clitext.ServiceUpdateRebuilding, clitext.Params{clitext.ParamInstalled: installed, clitext.ParamRan: cfg.BinPath}))
		cfg.BinPath = installed
	}
	if err := service.Update(ctx, messages, cfg, source, !input.Bool(servicecmd.ParamNoPull)); err != nil {
		return err
	}
	v := service.SourceVersion(ctx, source)
	fmt.Fprintln(os.Stderr, render(messages, lang, clitext.ServiceUpdateRebuilt, clitext.Params{clitext.ParamVersion: v}))
	return nil
}
