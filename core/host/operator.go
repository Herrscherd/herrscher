package host

import (
	"context"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/daemonlink"
)

func forwarderFor(layout RuntimeLayout) seedCommandForwarder {
	return func(ctx context.Context, path string, argv []string) (string, bool, error) {
		return daemonlink.Forward(ctx, layout, path, argv)
	}
}

func forwardDaemonOwnedCommands(reg *cli.Registry, layout RuntimeLayout, instID string, forward seedCommandForwarder, ownsState bool) {
	open := reg.Index().OpenFamilies()
	reg.Intercept(nil, func(facts command.Facts, next cli.Runner) cli.Runner {
		borrowsMemory := facts.Contributed && open[facts.Path[0]]
		if facts.Daemon == command.DaemonNone && !borrowsMemory {
			return next
		}
		return func(ctx context.Context, input command.Input) (contracts.Result, error) {
			target := daemonlink.CommandTarget(layout, instID)
			out, handled, err := forward(ctx, target, argvOf(facts, input))
			if handled {
				return contracts.DataResult(out), err
			}
			if err := localRunRefusal(facts, ownsState); err != nil {
				return contracts.Result{}, err
			}
			return next(ctx, input)
		}
	})
}

func localRunRefusal(facts command.Facts, ownsState bool) error {
	switch {
	case facts.Daemon == command.DaemonRequired:
		return errDaemonRequired
	case !ownsState && facts.StateLocked:
		return ErrStateLockBusy
	}
	return nil
}

func argvOf(facts command.Facts, input command.Input) []string {
	argv := append([]string(nil), facts.Path...)
	for _, param := range facts.Params {
		value, ok := input.Args[param.Name]
		if !ok {
			continue
		}
		if !param.ValueRequired && value == valueTrue {
			argv = append(argv, "--"+param.Name)
			continue
		}
		argv = append(argv, cli.FlagArg(param.Name, value)...)
	}
	argv = append(argv, input.Rest...)
	if input.JSON {
		argv = append(argv, "--json")
	}
	return argv
}
