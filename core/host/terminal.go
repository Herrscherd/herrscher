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

const (
	nsAccount                = "account"
	verbDefault              = "default"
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

// TerminalPaths lists every command that only a terminal can run.
func TerminalPaths() [][]string {
	return [][]string{
		{nsAccount, verbList},
		{nsAccount, verbAdd},
		{nsAccount, verbRemove},
		{nsAccount, verbDefault},
		{nsConnect, verbStatus},
		{nsConnect, verbLogin},
		{nsConnect, verbLogout},
		{nsProxy, verbCommand},
		{nsProxy, verbEvents},
		{nsSetup, verbCheck},
		{nsSetup, verbScreen},
		{nsSetup, verbRun},
		{nsPlugin, verbList},
		{nsPlugin, verbAdd},
		{nsPlugin, verbRm},
		{nsPlugin, verbPin},
		{nsPlugin, verbUnpin},
	}
}

// TerminalFamilies names the families whose commands only a terminal can run.
func TerminalFamilies() []string {
	var families []string
	for _, path := range TerminalPaths() {
		if !slices.Contains(families, path[0]) {
			families = append(families, path[0])
		}
	}
	return families
}

// NewTerminalRegistry builds the registry of the terminal families alone. It reads neither the configuration nor the state, so a host that cannot start can still be repaired by its setup.
func NewTerminalRegistry(cliMessages *clitext.Messages, hostMessages *Messages, runs TerminalRuns, lang i18n.Language) (*cli.Registry, error) {
	reg := newRegistry(cliMessages)
	if err := mountTerminalFamilies(reg, runs); err != nil {
		return nil, localizeHostError(hostMessages.owner, cliMessages, lang, err)
	}
	reg.Intercept(nil, func(_ contracts.Facts, next cli.Runner) cli.Runner {
		return func(ctx context.Context, input contracts.Input) (contracts.Result, error) {
			res, err := next(ctx, input)
			return res, localizeHostError(hostMessages.owner, cliMessages, lang, err)
		}
	})
	return reg, nil
}

// ValidateTerminalRuns reports each terminal command without a run and each run without a terminal command.
func ValidateTerminalRuns(runs TerminalRuns) error {
	declared := make(map[string]bool)
	var failures []error
	for _, path := range TerminalPaths() {
		key := TerminalKey(path...)
		declared[key] = true
		if runs[key] == nil {
			failures = append(failures, fmt.Errorf("%w: %s", errTerminalRunMissing, key))
		}
	}
	for _, key := range slices.Sorted(maps.Keys(runs)) {
		if !declared[key] {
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

// RefuseTerminal is the run of a terminal command in a process that is not a terminal.
func RefuseTerminal(path []string) TerminalRun {
	return func(context.Context, contracts.Input) (contracts.Result, error) {
		return contracts.Result{}, &terminalOnlyError{path: path}
	}
}

// RefusedTerminals refuses every terminal command, for a process that is not a terminal.
func RefusedTerminals() TerminalRuns {
	runs := make(TerminalRuns)
	for _, path := range TerminalPaths() {
		runs[TerminalKey(path...)] = RefuseTerminal(path)
	}
	return runs
}

func terminalOnlyText(cliMessages *clitext.Messages, lang i18n.Language, err error) (string, bool) {
	refusal, found := errors.AsType[*terminalOnlyError](err)
	if !found {
		return "", false
	}
	return renderText(cliMessages, lang, clitext.HostFaultTerminalOnly, refusal.params()), true
}

func terminalLeaf(runs TerminalRuns, path []string, effect contracts.Effect, failures *[]error) contracts.LeafNode {
	run, ok := runs[TerminalKey(path...)]
	if !ok || run == nil {
		*failures = append(*failures, fmt.Errorf("%w: %s", errTerminalRunMissing, TerminalKey(path...)))
		run = RefuseTerminal(path)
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
		terminalLeaf(runs, []string{nsAccount, verbAdd}, contracts.EffectAdmin, &failures).Bound(terminalInteractiveBound),
		terminalLeaf(runs, []string{nsAccount, verbRemove}, contracts.EffectAdmin, &failures).Bound(terminalInteractiveBound),
		terminalLeaf(runs, []string{nsAccount, verbDefault}, contracts.EffectAdmin, &failures),
	).Sessions(contracts.SessionNever).Stewards(contracts.SessionNever)
	if len(failures) > 0 {
		return contracts.FamilyNode{}, errors.Join(failures...)
	}
	return node, nil
}

func mountTerminalFamilies(reg *cli.Registry, runs TerminalRuns) error {
	if err := ValidateTerminalRuns(runs); err != nil {
		return err
	}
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
	return mountNative(reg, account, connectNode, proxyNode, setupNode, pluginNode)
}
