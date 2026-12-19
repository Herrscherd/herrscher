package host

import (
	"context"
	"slices"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/internal/authz"
)

func forwardedLocally() map[string]bool {
	return map[string]bool{verbSeed: true}
}

func daemonOnly() map[string]bool {
	return map[string]bool{"approve ask": true, nsMCP + " " + verbWeight: true}
}

func stateLockedLocally() map[string]bool {
	return map[string]bool{nsSession + " gateways": true}
}

func daemonOwned() [][]string {
	return [][]string{{nsSession}, {nsHost}, {nsApprove}, {"role"}, {nsMCP}, {paramProject}}
}

func forwarderFor(messages *hostMessages, layout RuntimeLayout) seedCommandForwarder {
	return func(ctx context.Context, path string, argv []string) (string, bool, error) {
		return dispatchToOperatorDaemon(ctx, messages, layout, path, argv)
	}
}

type commandRoute struct {
	daemon      contracts.Daemon
	stateLocked bool
	writes      bool
}

func commandRouteOf(index cli.CommandIndex, cmd contracts.Cmd) commandRoute {
	if facts, mounted := index.Mounted(cmd.Path); mounted {
		return commandRoute{daemon: facts.Daemon, stateLocked: facts.StateLocked, writes: facts.Effect != contracts.EffectRead}
	}
	return nativeRoute(cmd.Path, cmd.ReadOnly)
}

func nativeRoute(path []string, readOnly bool) commandRoute {
	verb := strings.Join(path, " ")
	return commandRoute{
		daemon:      nativeDaemon(path, verb),
		stateLocked: stateLockedLocally()[verb],
		writes:      authz.Writes(authz.Request{Path: path, ReadOnly: readOnly}),
	}
}

func nativeDaemon(path []string, verb string) contracts.Daemon {
	switch {
	case daemonOnly()[verb]:
		return contracts.DaemonRequired
	case !daemonOwnedPath(path), len(path) > 1 && forwardedLocally()[path[1]]:
		return contracts.DaemonNone
	}
	return contracts.DaemonIfRunning
}

func daemonOwnedPath(path []string) bool {
	for _, prefix := range daemonOwned() {
		if len(path) >= len(prefix) && slices.Equal(path[:len(prefix)], prefix) {
			return true
		}
	}
	return false
}

func forwardDaemonOwnedCommands(reg *cli.Registry, layout RuntimeLayout, instID string, forward seedCommandForwarder, ownsState bool) {
	index := reg.Index()
	reg.Intercept(nil, func(cmd contracts.Cmd, next cli.Runner) cli.Runner {
		route := commandRouteOf(index, cmd)
		if route.daemon == contracts.DaemonNone {
			return next
		}
		return func(ctx context.Context, input contracts.Input) (contracts.Result, error) {
			target := commandSocketTarget(layout, instID)
			out, handled, err := forward(ctx, target, argvOf(cmd, input))
			if handled {
				return contracts.DataResult(out), err
			}
			if err := localRunRefusal(route, ownsState); err != nil {
				return contracts.Result{}, err
			}
			return next(ctx, input)
		}
	})
}

func localRunRefusal(route commandRoute, ownsState bool) error {
	switch {
	case route.daemon == contracts.DaemonRequired:
		return errDaemonRequired
	case !ownsState && route.stateLocked:
		return ErrStateLockBusy
	}
	return nil
}

func argvOf(cmd contracts.Cmd, input contracts.Input) []string {
	argv := append([]string(nil), cmd.Path...)
	for _, param := range cmd.Params {
		value, ok := input.Args[param.Name]
		if !ok {
			continue
		}
		if !param.ValueRequired && value == valueTrue {
			argv = append(argv, "--"+param.Name)
			continue
		}
		argv = append(argv, "--"+param.Name, value)
	}
	argv = append(argv, input.Rest...)
	if input.JSON {
		argv = append(argv, "--json")
	}
	return argv
}
