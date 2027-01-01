package terminalcmd

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/localized"
)

// Run is the client-side run of a command that only a terminal can execute.
type Run = func(context.Context, command.Input) (contracts.Result, error)

var (
	errRunMissing = localized.NewSentinel(clitext.HostFaultTerminalRunMissing, "terminal command without run")
	errRunOrphan  = localized.NewSentinel(clitext.HostFaultTerminalRunOrphan, "run without terminal command")
)

// Runs gives the client run of each terminal command, keyed by Key of its path.
type Runs map[string]Run

// Key is the key of the terminal command at path.
func Key(path ...string) string {
	return strings.Join(path, " ")
}

// Complete refuses the commands mounted in reg that runs gives no run for.
func Complete(reg *cli.Registry, runs Runs) error {
	var failures []error
	leaves := reg.Index().Leaves()
	for index := range leaves {
		if key := Key(leaves[index].Path...); runs[key] == nil {
			failures = append(failures, fmt.Errorf("%w: %s", errRunMissing, key))
		}
	}
	return errors.Join(failures...)
}

func everyRunHasALeaf(reg *cli.Registry, runs Runs) error {
	var failures []error
	for _, key := range slices.Sorted(maps.Keys(runs)) {
		if _, mounted := reg.Index().Mounted(strings.Fields(key)); !mounted {
			failures = append(failures, fmt.Errorf("%w: %s", errRunOrphan, key))
		}
	}
	return errors.Join(failures...)
}

// OnlyError refuses a command asked anywhere but in a terminal.
type OnlyError struct {
	path []string
}

func (e *OnlyError) Error() string {
	return "this command runs in a terminal: " + strings.Join(e.path, " ")
}

// Phrase is the refusal in lang.
func (e *OnlyError) Phrase(messages *clitext.Messages, lang i18n.Language) string {
	return messages.Line(lang, clitext.HostFaultTerminalOnly, clitext.Params{clitext.ParamPath: strings.Join(e.path, " ")})
}

// Refuse is the run of the command at path outside a terminal.
func Refuse(path []string) Run {
	return func(context.Context, command.Input) (contracts.Result, error) {
		return contracts.Result{}, &OnlyError{path: path}
	}
}

func leafOf(runs Runs, path []string, effect contracts.Effect, failures *[]error) command.LeafNode {
	run := runs[Key(path...)]
	if run == nil {
		run = Refuse(path)
	}
	return command.Leaf(cli.TreeName(path[len(path)-1], failures), effect, run).Help(string(clitext.CommandHelpKey(path)))
}

// Mount adds the terminal families to reg, each command with its run in runs, and refuses a run no command takes.
func Mount(reg *cli.Registry, runs Runs) error {
	account, err := accountFamilyNode(runs)
	if err != nil {
		return err
	}
	connectNode, err := connectFamilyNode(runs)
	if err != nil {
		return err
	}
	proxyNode, err := proxyFamilyNode(runs)
	if err != nil {
		return err
	}
	setupNode, err := setupFamilyNode(runs)
	if err != nil {
		return err
	}
	pluginNode, err := pluginFamilyNode(runs)
	if err != nil {
		return err
	}
	err = reg.MountNative(account, connectNode, proxyNode, setupNode, pluginNode)
	if err != nil {
		return err
	}
	return everyRunHasALeaf(reg, runs)
}
