package terminalcmd

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"strings"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/envx"
	"github.com/Herrscherd/herrscher/core/localized"
)

var (
	// ErrHostFlagOnDaemon refuses, in the daemon, the flag that names a host module of the machine running the command.
	ErrHostFlagOnDaemon = localized.NewSentinel(clitext.HostFaultHostFlagDaemon, "--host names a host module on the machine that runs the command, the daemon never reads it")
	errOwnBinary        = localized.NewSentinel(clitext.HostFaultHostVerbBinary, "herrscher: this binary cannot name itself, so the daemon cannot run the verb")
	errModuleFlag       = localized.NewSentinel(clitext.HostFaultPluginModuleFlag, "herrscher plugin: a module path never starts with -")
)

type childError struct {
	verb   string
	output string
	cause  error
}

func (f *childError) Error() string {
	text := strings.TrimSpace(f.output)
	if text == "" {
		return "herrscher " + f.verb + ": " + f.cause.Error()
	}
	return text
}

func (f *childError) Unwrap() error { return f.cause }

type childVerb struct {
	path          []string
	wait          time.Duration
	argv          func(contracts.Input) ([]string, error)
	exitIsVerdict bool
}

func (verb childVerb) run(ctx context.Context, input contracts.Input) (contracts.Result, error) {
	if _, given := input.Lookup(HostFlagParam); given {
		return contracts.Result{}, ErrHostFlagOnDaemon
	}
	binary, err := os.Executable()
	if err != nil {
		return contracts.Result{}, errOwnBinary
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
		return contracts.Result{}, &childError{verb: strings.Join(verb.path, " "), output: output.String(), cause: runErr}
	}
	return contracts.DataResult(strings.TrimRight(output.String(), "\n")), nil
}

func (verb childVerb) child(ctx context.Context, binary string, input contracts.Input) (*exec.Cmd, error) {
	args, err := verb.argv(input)
	if err != nil {
		return nil, err
	}
	command := exec.CommandContext(ctx, binary, args...)
	command.Env = callerLanguageEnv(ctx, withoutVariable(os.Environ(), envx.CommandSocketVar))
	command.Stdin = bytes.NewReader(nil)
	return command, nil
}

func callerLanguageEnv(ctx context.Context, environ []string) []string {
	lang, sent := clitext.CallerLanguageSet(ctx)
	if !sent {
		return environ
	}
	return append(withoutVariable(environ, i18n.OperatorLanguageEnv), i18n.OperatorLanguageEnv+"="+lang.String())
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
	if module := strings.TrimSpace(input.Get(ModuleParam)); module != "" {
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
	args := append([]string{familyPlugin, sub, flagYes}, flagIf(input, NoBuildParam, flagNoBuild)...)
	return append(args, modules...), nil
}

// SetupCheckPath is the path of the command that checks the install.
func SetupCheckPath() []string { return []string{familySetup, verbCheck} }

func setupRunPath() []string { return []string{familySetup, verbRun} }

func setupScreenPath() []string { return []string{familySetup, verbScreen} }

func setupCheckVerb() childVerb {
	return childVerb{path: SetupCheckPath(), wait: childReadWait, exitIsVerdict: true, argv: func(input contracts.Input) ([]string, error) {
		return append(append(SetupCheckPath(), flagIf(input, ProbeParam, flagProbe)...), jsonIf(input)...), nil
	}}
}

func setupScreenVerb() childVerb {
	return childVerb{path: setupScreenPath(), wait: childReadWait, argv: func(input contracts.Input) ([]string, error) {
		return append(setupScreenPath(), input.Rest...), nil
	}}
}

func pluginListVerb() childVerb {
	return childVerb{path: []string{familyPlugin, VerbList}, wait: childReadWait, argv: func(contracts.Input) ([]string, error) {
		return []string{familyPlugin, VerbList}, nil
	}}
}

func pluginAddVerb() childVerb {
	return childVerb{path: []string{familyPlugin, VerbAdd}, wait: childBuildWait, argv: func(input contracts.Input) ([]string, error) {
		return pluginArgv(input, VerbAdd)
	}}
}

func pluginRemoveVerb() childVerb {
	return childVerb{path: []string{familyPlugin, verbRm}, wait: childBuildWait, argv: func(input contracts.Input) ([]string, error) {
		return pluginArgv(input, VerbRemove)
	}}
}

func childVerbs() []childVerb {
	return []childVerb{setupCheckVerb(), setupScreenVerb(), pluginListVerb(), pluginAddVerb(), pluginRemoveVerb(), connectStatusVerb()}
}

// DaemonRuns are the runs the daemon gives itself, each a child of the herrscher program bounded by its own wait.
func DaemonRuns() Runs {
	runs := make(Runs)
	for _, verb := range childVerbs() {
		runs[Key(verb.path...)] = verb.run
	}
	return runs
}

func childLeaf(runs Runs, verb childVerb, effect contracts.Effect, failures *[]error) contracts.LeafNode {
	return leafOf(runs, verb.path, effect, failures).Wait(verb.wait).Bound(verb.wait).ExitIsVerdict(verb.exitIsVerdict)
}

func connectStatusVerb() childVerb {
	return childVerb{path: []string{familyConnect, verbStatus}, wait: childReadWait, argv: func(input contracts.Input) ([]string, error) {
		return append([]string{familyConnect, verbStatus}, jsonIf(input)...), nil
	}}
}
