package main

import (
	"context"
	"os"
	"path/filepath"

	"github.com/Herrscherd/herrscher/core/agenttools"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/condensecmd"
	"github.com/Herrscherd/herrscher/core/errortext"
	"github.com/Herrscherd/herrscher/core/host"
	"github.com/Herrscherd/herrscher/core/statedir"
	"github.com/Herrscherd/herrscher/core/vault/vaultcmd"
)

const hookBlockingExit = 2

func runCondense(ctx context.Context, messages *clitext.Messages, args []string) error {
	needs := condensecmd.Needs{Messages: messages, StateDir: filepath.Dir(statedir.DefaultStatePath()), Stdout: os.Stdout, Stderr: os.Stderr}
	if code := condensecmd.Run(ctx, needs, args); code != 0 {
		return exitStatusError{code: code}
	}
	return nil
}

func runApprove(ctx context.Context, layout host.RuntimeLayout, messages *clitext.Messages, args []string) error {
	if len(args) > 0 && args[0] == "hook" {
		if err := agenttools.RunApprovalHook(ctx, layout, messages, os.Stdin, os.Stdout, os.Stderr, agenttools.ParseHookOptions(args[1:])); err != nil {
			return exitStatusError{code: hookBlockingExit}
		}
		return nil
	}
	return runRegistryVerb(ctx, layout, messages, "approve", args)
}

func runVault(ctx context.Context, layout host.RuntimeLayout, messages *clitext.Messages, args []string) error {
	lang := clitext.ClientLanguage()
	if len(args) == 0 || args[0] != vaultcmd.VerbExport {
		return runForwarded(ctx, layout, messages, vaultcmd.FamilyName, args)
	}
	input, err := vaultcmd.ParseExport(messages, args[1:])
	if err != nil {
		return cli.Localize(messages, err, lang)
	}
	if _, given := input.Lookup(vaultcmd.ParamOut); !given {
		return runForwarded(ctx, layout, messages, vaultcmd.FamilyName, args)
	}
	forward := func(ctx context.Context, argv []string) (string, bool, error) {
		return forwardUnknownVerb(ctx, layout, argv)
	}
	reply, handled, err := vaultcmd.ExportFile(ctx, messages, lang, forward, input)
	if !handled {
		return runForwarded(ctx, layout, messages, vaultcmd.FamilyName, args)
	}
	if err != nil {
		return errortext.Localize(messages, lang, err)
	}
	return writeCLIText(os.Stdout, reply)
}

func runSession(ctx context.Context, layout host.RuntimeLayout, messages *clitext.Messages, args []string) error {
	if len(args) > 0 && args[0] == watchVerb {
		return runSessionWatch(ctx, layout, messages, watchVerb, args[1:])
	}
	return runRegistryVerb(ctx, layout, messages, verbSession, args)
}

func runMCPWeight(ctx context.Context, layout host.RuntimeLayout, messages *clitext.Messages, args []string) error {
	ctx, cancel := context.WithTimeout(ctx, host.MCPWeightDeadline)
	defer cancel()
	return runRegistryVerb(ctx, layout, messages, "mcp", args)
}
