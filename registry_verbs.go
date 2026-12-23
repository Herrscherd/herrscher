package main

import (
	"context"
	"os"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/host"
)

const hookBlockingExit = 2

const condenseVerb = "condense"

func runCondense(ctx context.Context, messages *clitext.Messages, hostMessages *host.Messages, args []string) error {
	if code := host.RunCondense(ctx, messages, hostMessages, os.Stdout, os.Stderr, args); code != 0 {
		return exitStatusError{code: code}
	}
	return nil
}

func runApprove(ctx context.Context, layout host.RuntimeLayout, messages *clitext.Messages, hostMessages *host.Messages, args []string) error {
	if len(args) > 0 && args[0] == "hook" {
		if err := host.RunApprovalHook(ctx, layout, hostMessages, os.Stdin, os.Stdout, os.Stderr, host.ParseHookOptions(args[1:])); err != nil {
			return exitStatusError{code: hookBlockingExit}
		}
		return nil
	}
	return runRegistryVerb(ctx, layout, messages, hostMessages, "approve", args)
}

func runVault(ctx context.Context, layout host.RuntimeLayout, messages *clitext.Messages, hostMessages *host.Messages, args []string) error {
	lang := clitext.ClientLanguage()
	if len(args) == 0 || args[0] != host.VaultVerbExport {
		return runForwarded(ctx, layout, messages, hostMessages, "vault", args)
	}
	input, err := host.ParseVaultExport(messages, args[1:])
	if err != nil {
		return cli.Localize(messages, err, lang)
	}
	if _, given := input.Lookup(host.VaultParamOut); !given {
		return runForwarded(ctx, layout, messages, hostMessages, "vault", args)
	}
	forward := func(ctx context.Context, argv []string) (string, bool, error) {
		return forwardUnknownVerb(ctx, layout, hostMessages, argv)
	}
	reply, handled, err := host.ExportVaultFile(ctx, messages, lang, forward, input)
	if !handled {
		return runForwarded(ctx, layout, messages, hostMessages, "vault", append([]string{host.VaultVerbExport}, cli.FlagArg(host.VaultParamTo, input.Get(host.VaultParamTo))...))
	}
	if err != nil {
		return hostMessages.Localize(messages, lang, err)
	}
	return writeCLIText(os.Stdout, reply)
}

func runSession(ctx context.Context, layout host.RuntimeLayout, messages *clitext.Messages, hostMessages *host.Messages, args []string) error {
	if len(args) > 0 && args[0] == watchVerb {
		return runSessionWatch(ctx, layout, messages, hostMessages, watchVerb, args[1:])
	}
	return runRegistryVerb(ctx, layout, messages, hostMessages, verbSession, args)
}

func runAgent(ctx context.Context, layout host.RuntimeLayout, messages *clitext.Messages, hostMessages *host.Messages, args []string) error {
	return runRegistryVerb(ctx, layout, messages, hostMessages, "agent", args)
}

func runHost(ctx context.Context, layout host.RuntimeLayout, messages *clitext.Messages, hostMessages *host.Messages, args []string) error {
	return runRegistryVerb(ctx, layout, messages, hostMessages, "host", args)
}

func runRole(ctx context.Context, layout host.RuntimeLayout, messages *clitext.Messages, hostMessages *host.Messages, args []string) error {
	return runRegistryVerb(ctx, layout, messages, hostMessages, "role", args)
}

func runMCPWeight(ctx context.Context, layout host.RuntimeLayout, messages *clitext.Messages, hostMessages *host.Messages, args []string) error {
	ctx, cancel := context.WithTimeout(ctx, host.MCPWeightDeadline)
	defer cancel()
	return runRegistryVerb(ctx, layout, messages, hostMessages, "mcp", args)
}

func runMemory(ctx context.Context, layout host.RuntimeLayout, messages *clitext.Messages, hostMessages *host.Messages, args []string) error {
	return runRegistryVerb(ctx, layout, messages, hostMessages, "memory", args)
}

func runModels(ctx context.Context, layout host.RuntimeLayout, messages *clitext.Messages, hostMessages *host.Messages, args []string) error {
	return runRegistryVerb(ctx, layout, messages, hostMessages, "models", args)
}
