package host

import (
	"context"
	"errors"
	"strings"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
)

const (
	nsAccount                = "account"
	verbDefault              = "default"
	terminalInteractiveBound = time.Hour
)

// TerminalRun is the client-side run of a command that only a terminal can execute.
type TerminalRun = func(context.Context, contracts.Input) (contracts.Result, error)

// TerminalRunner gives the terminal run of the command at path.
type TerminalRunner func(path []string) TerminalRun

type terminalOnlyError struct {
	path []string
}

func (e *terminalOnlyError) Error() string {
	return "this command runs in a terminal: " + strings.Join(e.path, " ")
}

func (e *terminalOnlyError) params() clitext.Params {
	return clitext.Params{clitext.ParamPath: strings.Join(e.path, " ")}
}

// RefuseTerminal is the run of a terminal command in a process that is not a terminal.
func RefuseTerminal(path []string) TerminalRun {
	return func(context.Context, contracts.Input) (contracts.Result, error) {
		return contracts.Result{}, &terminalOnlyError{path: path}
	}
}

func terminalOnlyText(cliMessages *clitext.Messages, lang i18n.Language, err error) (string, bool) {
	refusal, found := errors.AsType[*terminalOnlyError](err)
	if !found {
		return "", false
	}
	return renderText(cliMessages, lang, clitext.HostFaultTerminalOnly, refusal.params()), true
}

func terminalRunsOf(options Options) TerminalRunner {
	if options.Terminal != nil {
		return options.Terminal
	}
	return RefuseTerminal
}

func terminalLeaf(runs TerminalRunner, path []string, effect contracts.Effect, failures *[]error) contracts.LeafNode {
	return contracts.Leaf(cli.TreeName(path[len(path)-1], failures), effect, runs(path)).Help(string(clitext.CommandHelpKey(path)))
}

func proxyFamilyNode(runs TerminalRunner) (contracts.FamilyNode, error) {
	var failures []error
	node := contracts.Family(
		cli.TreeName(nsProxy, &failures), contracts.RoleOperator,
		terminalLeaf(runs, []string{nsProxy, verbCommand}, contracts.EffectAdmin, &failures).Bound(terminalInteractiveBound),
		terminalLeaf(runs, []string{nsProxy, verbEvents}, contracts.EffectRead, &failures).Bound(terminalInteractiveBound),
	).Sessions(contracts.SessionNever).Stewards(contracts.SessionNever)
	if len(failures) > 0 {
		return contracts.FamilyNode{}, errors.Join(failures...)
	}
	return node, nil
}

func accountFamilyNode(runs TerminalRunner) (contracts.FamilyNode, error) {
	var failures []error
	node := contracts.Family(
		cli.TreeName(nsAccount, &failures), contracts.RoleOperator,
		terminalLeaf(runs, []string{nsAccount, verbList}, contracts.EffectAdmin, &failures),
		terminalLeaf(runs, []string{nsAccount, verbAdd}, contracts.EffectAdmin, &failures).Bound(terminalInteractiveBound),
		terminalLeaf(runs, []string{nsAccount, verbRemove}, contracts.EffectAdmin, &failures).Bound(terminalInteractiveBound),
		terminalLeaf(runs, []string{nsAccount, verbDefault}, contracts.EffectAdmin, &failures),
	).Sessions(contracts.SessionNever).Stewards(contracts.SessionNever)
	if len(failures) > 0 {
		return contracts.FamilyNode{}, errors.Join(failures...)
	}
	return node, nil
}
