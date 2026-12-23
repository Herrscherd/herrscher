package host

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"strings"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/language"
	"github.com/Herrscherd/herrscher/core/localized"
)

// ConnectHostParam is the name of the --host flag of connect login and connect logout.
const ConnectHostParam = "host"

// ConnectFoldersParam is the name of the --folders flag of connect login.
const ConnectFoldersParam = "folders"

const (
	hostVerbReadWait  = 2 * time.Minute
	hostVerbBuildWait = 15 * time.Minute
	paramModule       = "module"
	paramProbe        = "probe"
	paramNoBuild      = "no_build"
	paramNoBuildFlag  = "no-build"
	nsSetup           = "setup"
	nsConnect         = "connect"
	nsProxy           = "proxy"
	verbCommand       = "command"
	verbEvents        = "events"
	nsPlugin          = "plugin"
	verbCheck         = "check"
	verbScreen        = "screen"
	verbStatus        = "status"
	verbLogin         = "login"
	verbLogout        = "logout"
	verbRm            = "rm"
	flagYes           = "--yes"
	flagNoBuild       = "--no-build"
	flagProbe         = "--probe"
	pluginResource    = contracts.Resource(nsPlugin)
)

var (
	errHostVerbBinary = localized.NewSentinel(clitext.HostFaultHostVerbBinary, "herrscher: this binary cannot name itself, so the daemon cannot run the verb")
	errModuleFlag     = localized.NewSentinel(clitext.HostFaultPluginModuleFlag, "herrscher plugin: a module path never starts with -")
)

type hostVerbError struct {
	verb   string
	output string
	cause  error
}

func (f *hostVerbError) Error() string {
	text := strings.TrimSpace(f.output)
	if text == "" {
		return "herrscher " + f.verb + ": " + f.cause.Error()
	}
	return text
}

func (f *hostVerbError) Unwrap() error { return f.cause }

type selfExec struct {
	path          []string
	wait          time.Duration
	argv          func(contracts.Input) ([]string, error)
	exitIsVerdict bool
}

func (verb selfExec) leaf(effect contracts.Effect, failures *[]error) contracts.LeafNode {
	leaf := contracts.Leaf(cli.TreeName(verb.path[len(verb.path)-1], failures), effect, verb.run).Wait(verb.wait).Bound(verb.wait)
	if verb.exitIsVerdict {
		leaf = leaf.ExitIsVerdict(true)
	}
	return leaf
}

func (verb selfExec) run(ctx context.Context, input contracts.Input) (contracts.Result, error) {
	binary, err := os.Executable()
	if err != nil {
		return contracts.Result{}, errHostVerbBinary
	}
	bounded, cancel := context.WithTimeout(ctx, verb.wait)
	defer cancel()
	command, err := verb.child(bounded, binary, input)
	if err != nil {
		return contracts.Result{}, err
	}
	var output bytes.Buffer
	command.Stdout, command.Stderr = &output, &output
	if runErr := command.Run(); runErr != nil {
		if _, exited := errors.AsType[*exec.ExitError](runErr); exited && verb.exitIsVerdict && strings.TrimSpace(output.String()) != "" {
			return contracts.DataResult(strings.TrimRight(output.String(), "\n")), nil
		}
		return contracts.Result{}, &hostVerbError{verb: strings.Join(verb.path, " "), output: output.String(), cause: runErr}
	}
	return contracts.DataResult(strings.TrimRight(output.String(), "\n")), nil
}

func (verb selfExec) child(ctx context.Context, binary string, input contracts.Input) (*exec.Cmd, error) {
	args, err := verb.argv(input)
	if err != nil {
		return nil, err
	}
	command := exec.CommandContext(ctx, binary, args...)
	command.Env = callerLanguageEnv(ctx, withoutVariable(os.Environ(), SessionCommandSocketVar))
	command.Stdin = bytes.NewReader(nil)
	return command, nil
}

func callerLanguageEnv(ctx context.Context, environ []string) []string {
	lang, sent := clitext.CallerLanguageSet(ctx)
	if !sent {
		return environ
	}
	return append(withoutVariable(environ, language.EnvVar), language.EnvVar+"="+lang.String())
}

func withoutVariable(environ []string, name string) []string {
	kept := make([]string, 0, len(environ))
	for _, pair := range environ {
		if !strings.HasPrefix(pair, name+"=") {
			kept = append(kept, pair)
		}
	}
	return kept
}

func flagIf(input contracts.Input, name, flag string) []string {
	if input.Bool(name) {
		return []string{flag}
	}
	return nil
}

func jsonIf(input contracts.Input) []string {
	if input.JSON {
		return []string{"--json"}
	}
	return nil
}

func moduleOf(input contracts.Input) ([]string, error) {
	modules := input.Rest
	if module := strings.TrimSpace(input.Get(paramModule)); module != "" {
		modules = []string{module}
	}
	for _, module := range modules {
		if strings.HasPrefix(module, "-") {
			return nil, errModuleFlag
		}
	}
	return modules, nil
}

func pluginArgv(input contracts.Input, sub string) ([]string, error) {
	modules, err := moduleOf(input)
	if err != nil {
		return nil, err
	}
	return append(append([]string{nsPlugin, sub, flagYes}, noBuildFlag(input)...), modules...), nil
}

func noBuildFlag(input contracts.Input) []string {
	if input.Bool(paramNoBuildFlag) || input.Bool(paramNoBuild) {
		return []string{flagNoBuild}
	}
	return nil
}

func setupCheckPath() []string { return []string{nsSetup, verbCheck} }

func setupCheckVerb() selfExec {
	return selfExec{path: setupCheckPath(), wait: hostVerbReadWait, exitIsVerdict: true, argv: func(input contracts.Input) ([]string, error) {
		return append(append(setupCheckPath(), flagIf(input, paramProbe, flagProbe)...), jsonIf(input)...), nil
	}}
}

func setupScreenVerb() selfExec {
	return selfExec{path: []string{nsSetup, verbScreen}, wait: hostVerbReadWait, argv: func(input contracts.Input) ([]string, error) {
		return append([]string{nsSetup, verbScreen}, input.Rest...), nil
	}}
}

func pluginListVerb() selfExec {
	return selfExec{path: []string{nsPlugin, verbList}, wait: hostVerbReadWait, argv: func(contracts.Input) ([]string, error) {
		return []string{nsPlugin, verbList}, nil
	}}
}

func pluginAddVerb() selfExec {
	return selfExec{path: []string{nsPlugin, verbAdd}, wait: hostVerbBuildWait, argv: func(input contracts.Input) ([]string, error) {
		return pluginArgv(input, verbAdd)
	}}
}

func pluginRemoveVerb() selfExec {
	return selfExec{path: []string{nsPlugin, verbRm}, wait: hostVerbBuildWait, argv: func(input contracts.Input) ([]string, error) {
		return pluginArgv(input, verbRemove)
	}}
}

func setupFamilyNode() (contracts.FamilyNode, error) {
	var failures []error
	check, screen := setupCheckVerb(), setupScreenVerb()
	node := contracts.Family(
		cli.TreeName(nsSetup, &failures), contracts.RoleViewer,
		check.leaf(contracts.EffectRead, &failures).Param(paramProbe, clitext.ManageFlagSetupProbe, false),
		screen.leaf(contracts.EffectRead, &failures),
	).Sessions(contracts.SessionAll)
	if len(failures) > 0 {
		return contracts.FamilyNode{}, errors.Join(failures...)
	}
	return node, nil
}

func pluginFamilyNode() (contracts.FamilyNode, error) {
	var failures []error
	list, add, remove := pluginListVerb(), pluginAddVerb(), pluginRemoveVerb()
	node := contracts.Family(
		cli.TreeName(nsPlugin, &failures), contracts.RoleOperator,
		list.leaf(contracts.EffectRead, &failures).Role(contracts.RoleViewer).Sessions(contracts.SessionAll),
		withPluginParams(add.leaf(contracts.EffectAdmin, &failures)).Access(pluginResource),
		withPluginParams(remove.leaf(contracts.EffectAdmin, &failures)).Access(pluginResource),
	)
	if len(failures) > 0 {
		return contracts.FamilyNode{}, errors.Join(failures...)
	}
	return node, nil
}

func withPluginParams(leaf contracts.LeafNode) contracts.LeafNode {
	return leaf.
		ValueParam(paramModule, clitext.CmdParamPluginModule, false).
		Param(paramNoBuildFlag, clitext.CmdParamPluginNoBuild, false).
		Param(paramNoBuild, clitext.CmdParamPluginNoBuild, false)
}

func connectFamilyNode(options Options) (contracts.FamilyNode, error) {
	runs := terminalRunsOf(options)
	var failures []error
	node := contracts.Family(
		cli.TreeName(nsConnect, &failures), contracts.RoleOperator,
		connectStatusLeaf(options, &failures),
		terminalLeaf(runs, []string{nsConnect, verbLogin}, contracts.EffectWrite, &failures).Bound(terminalInteractiveBound).
			ValueParam(ConnectHostParam, clitext.CmdParamConnectHost, false).
			ValueParam(ConnectFoldersParam, clitext.CmdParamConnectFolders, false),
		terminalLeaf(runs, []string{nsConnect, verbLogout}, contracts.EffectWrite, &failures).
			ValueParam(ConnectHostParam, clitext.CmdParamConnectHost, false),
	).Sessions(contracts.SessionNever).Stewards(contracts.SessionNever)
	if len(failures) > 0 {
		return contracts.FamilyNode{}, errors.Join(failures...)
	}
	return node, nil
}

func connectStatusLeaf(options Options, failures *[]error) contracts.LeafNode {
	path := []string{nsConnect, verbStatus}
	var leaf contracts.LeafNode
	if options.Terminal == nil {
		leaf = connectStatusVerb().leaf(contracts.EffectRead, failures)
	} else {
		leaf = terminalLeaf(options.Terminal, path, contracts.EffectRead, failures)
	}
	return leaf.Role(contracts.RoleViewer).Sessions(contracts.SessionReads).Stewards(contracts.SessionReads)
}

func connectStatusVerb() selfExec {
	return selfExec{path: []string{nsConnect, verbStatus}, wait: hostVerbReadWait, argv: func(input contracts.Input) ([]string, error) {
		return append([]string{nsConnect, verbStatus}, jsonIf(input)...), nil
	}}
}
