package host

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/localized"
)

// ParamAccountHost names the host on which `account add` connects the account.
const ParamAccountHost = "host"

const (
	nsAccount                = "account"
	verbDefault              = "default"
	verbLabel                = "label"
	terminalInteractiveBound = time.Hour
)

// TerminalRun is the client-side run of a command that only a terminal can execute.
type TerminalRun = func(context.Context, contracts.Input) (contracts.Result, error)

var (
	errTerminalRunMissing = localized.NewSentinel(clitext.HostFaultTerminalRunMissing, "terminal command without run")
	errTerminalRunOrphan  = localized.NewSentinel(clitext.HostFaultTerminalRunOrphan, "run without terminal command")
)

// TerminalRuns gives the client run of each terminal command, keyed by TerminalKey of its path.
type TerminalRuns map[string]TerminalRun

// TerminalKey is the key of the terminal command at path.
func TerminalKey(path ...string) string {
	return strings.Join(path, " ")
}

// NewTerminalRegistry builds the registry of the terminal families alone. It reads neither the configuration nor the state, so a host that cannot start can still be repaired by its setup.
func NewTerminalRegistry(messages *clitext.Messages, runs TerminalRuns, lang i18n.Language) (*cli.Registry, error) {
	reg := newRegistry(messages)
	err := mountTerminalFamilies(reg, runs)
	if err == nil {
		err = checkEveryTerminalLeafHasARun(reg, runs)
	}
	if err != nil {
		return nil, LocalizeError(messages, lang, err)
	}
	reg.Intercept(nil, func(_ contracts.Facts, next cli.Runner) cli.Runner {
		return func(ctx context.Context, input contracts.Input) (contracts.Result, error) {
			res, err := next(ctx, input)
			return res, LocalizeError(messages, lang, err)
		}
	})
	return reg, nil
}

func checkEveryTerminalLeafHasARun(reg *cli.Registry, runs TerminalRuns) error {
	var failures []error
	leaves := reg.Index().Leaves()
	for index := range leaves {
		if key := TerminalKey(leaves[index].Path...); runs[key] == nil {
			failures = append(failures, fmt.Errorf("%w: %s", errTerminalRunMissing, key))
		}
	}
	return errors.Join(failures...)
}

func checkEveryTerminalRunHasALeaf(reg *cli.Registry, runs TerminalRuns) error {
	var failures []error
	for _, key := range slices.Sorted(maps.Keys(runs)) {
		if _, mounted := reg.Index().Mounted(strings.Fields(key)); !mounted {
			failures = append(failures, fmt.Errorf("%w: %s", errTerminalRunOrphan, key))
		}
	}
	return errors.Join(failures...)
}

type terminalOnlyError struct {
	path []string
}

func (e *terminalOnlyError) Error() string {
	return "this command runs in a terminal: " + strings.Join(e.path, " ")
}

func (e *terminalOnlyError) params() clitext.Params {
	return clitext.Params{clitext.ParamPath: strings.Join(e.path, " ")}
}

func refuseTerminal(path []string) TerminalRun {
	return func(context.Context, contracts.Input) (contracts.Result, error) {
		return contracts.Result{}, &terminalOnlyError{path: path}
	}
}

func terminalOnlyText(messages *clitext.Messages, lang i18n.Language, err error) (string, bool) {
	refusal, found := errors.AsType[*terminalOnlyError](err)
	if !found {
		return "", false
	}
	return messages.Line(lang, clitext.HostFaultTerminalOnly, refusal.params()), true
}

func terminalLeaf(runs TerminalRuns, path []string, effect contracts.Effect, failures *[]error) contracts.LeafNode {
	run := runs[TerminalKey(path...)]
	if run == nil {
		run = refuseTerminal(path)
	}
	return contracts.Leaf(cli.TreeName(path[len(path)-1], failures), effect, run).Help(string(clitext.CommandHelpKey(path)))
}

func proxyFamilyNode(runs TerminalRuns) (contracts.FamilyNode, error) {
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

func accountFamilyNode(runs TerminalRuns) (contracts.FamilyNode, error) {
	var failures []error
	node := contracts.Family(
		cli.TreeName(nsAccount, &failures), contracts.RoleOperator,
		terminalLeaf(runs, []string{nsAccount, verbList}, contracts.EffectAdmin, &failures),
		terminalLeaf(runs, []string{nsAccount, verbAdd}, contracts.EffectAdmin, &failures).Bound(terminalInteractiveBound).
			ValueParam(ParamAccountHost, clitext.CmdParamAccountAddHost, false),
		terminalLeaf(runs, []string{nsAccount, verbRemove}, contracts.EffectAdmin, &failures).Bound(terminalInteractiveBound),
		terminalLeaf(runs, []string{nsAccount, verbDefault}, contracts.EffectAdmin, &failures),
		terminalLeaf(runs, []string{nsAccount, verbLabel}, contracts.EffectWrite, &failures),
	).Sessions(contracts.SessionNever).Stewards(contracts.SessionNever)
	if len(failures) > 0 {
		return contracts.FamilyNode{}, errors.Join(failures...)
	}
	return node, nil
}

func mountTerminalFamilies(reg *cli.Registry, runs TerminalRuns) error {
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
	return checkEveryTerminalRunHasALeaf(reg, runs)
}
