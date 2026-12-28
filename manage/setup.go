package manage

import (
	"context"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Herrscherd/herrscher/core/terminalcmd"

	tea "github.com/charmbracelet/bubbletea"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/agentlaunch"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/envx"
	"github.com/Herrscherd/herrscher/core/localized"
	"github.com/Herrscherd/herrscher/core/statedir"
	"github.com/Herrscherd/herrscher/internal/errwriter"
)

var (
	errUnknownSection      = localized.CauseError("unknown setup section")
	errNeedsTerminal       = localized.CauseError("setup needs an interactive terminal")
	errStackTakesNoSection = localized.CauseError("setup composing a stack takes no section")
	errStackFlagNeedsYes   = localized.CauseError("flag only applies when setup composes a stack")
)

const (
	sectionModules     = "modules"
	sectionRoute       = "route"
	sectionConnections = "connections"
)

func setupSections(available setupModules) map[string]setupScreen {
	sections := map[string]setupScreen{
		sectionModules:     screenModules,
		sectionRoute:       screenRoute,
		sectionConnections: screenConnections,
	}
	for _, mod := range available.configurable() {
		sections[mod.Kind] = moduleScreen(mod)
	}
	return sections
}

func sectionList(available setupModules) string {
	names := slices.Sorted(maps.Keys(setupSections(available)))
	return clitext.Pipes(names)
}

// SetupRun configures the host. On a terminal it opens the interactive setup:
// it picks the modules, configures each of them (signing in where one
// asks for it), writes the settings and, on a source host, rewrites plugins.go and
// rebuilds. An optional section name opens that screen directly; an existing
// settings file opens the dashboard. With --yes or a stack parameter it composes the
// stack without prompting, which is the path for scripts.
func SetupRun(ctx context.Context, messages *clitext.Messages, input contracts.Input) int {
	out, errOut := errwriter.New(os.Stdout), errwriter.New(os.Stderr)
	terminal := isTerminal(os.Stdin) && isTerminal(os.Stdout)
	return errwriter.Finish(setupHost(ctx, messages, availableModules(), out, errOut, terminal, input), out, errOut)
}

func setupHost(ctx context.Context, messages *clitext.Messages, available setupModules, out, errOut *errwriter.Writer, terminal bool, input contracts.Input) int {
	if input.Bool(terminalcmd.ListParam) {
		writeCatalog(messages, out, available)
		return 0
	}
	hostDir := input.Get(terminalcmd.HostFlagParam)
	if hostDir != "" {
		if _, err := resolveHost(messages, hostDir); err != nil {
			errOut.Println(err)
			return exitUsage
		}
	}
	stack := input.Bool(terminalcmd.YesParam) || stackFlagsSet(input)
	if err := checkSetupMode(messages, input, stack); err != nil {
		errOut.Println(err)
		return exitUsage
	}
	if stack {
		return composeStack(ctx, messages, out, errOut, stackOptions{modules: available, hostDir: hostDir, noBuild: input.Bool(terminalcmd.NoBuildParam), noTrial: input.Bool(terminalcmd.NoTrialParam), choices: setupChoices(available, input), extras: withModules(input)})
	}
	screen, err := setupEntry(messages, available, input.Rest)
	if err != nil {
		errOut.Println(err)
		return exitUsage
	}
	if !terminal {
		errOut.Println(failure(messages, errNeedsTerminal, clitext.SetupNeedsTerminal, nil))
		return 1
	}
	deps := liveDeps(messages, available, hostDir)
	return runSetup(ctx, messages, errOut, deps, screen)
}

func setupChoices(available setupModules, input contracts.Input) map[string]string {
	choices := make(map[string]string, len(categories()))
	for _, cat := range categories() {
		choices[cat] = available.recommendedKind(cat)
		if kind, given := input.Lookup(cat); given {
			choices[cat] = kind
		}
	}
	return choices
}

func withModules(input contracts.Input) []string {
	var modules []string
	for _, module := range strings.Split(input.Get(terminalcmd.WithParam), ",") {
		if module = strings.TrimSpace(module); module != "" {
			modules = append(modules, module)
		}
	}
	return modules
}

func checkSetupMode(messages *clitext.Messages, input contracts.Input, stack bool) error {
	if stack {
		if len(input.Rest) > 0 {
			return failure(messages, errStackTakesNoSection, clitext.SetupStackTakesNoSection, clitext.Params{clitext.ParamName: input.Rest[0]})
		}
		return nil
	}
	for _, name := range []string{terminalcmd.NoBuildParam, terminalcmd.NoTrialParam} {
		if _, given := input.Lookup(name); given {
			return failure(messages, errStackFlagNeedsYes, clitext.SetupStackFlagNeedsYes, clitext.Params{clitext.ParamName: name})
		}
	}
	return nil
}

func setupEntry(messages *clitext.Messages, available setupModules, rest []string) (setupScreen, error) {
	switch len(rest) {
	case 0:
		if _, err := os.Stat(envTarget()); err == nil {
			return screenHub, nil
		}
		return screenWelcome, nil
	case 1:
		if screen, ok := setupSections(available)[rest[0]]; ok {
			return screen, nil
		}
		return screenWelcome, failure(messages, errUnknownSection, clitext.SetupUnknownSection, clitext.Params{clitext.ParamName: rest[0]})
	}
	return screenWelcome, failure(messages, errUnknownSection, clitext.SetupUsage, clitext.Params{clitext.ParamName: sectionList(available)})
}

func liveDeps(messages *clitext.Messages, available setupModules, hostDir string) setupDeps {
	models := agentlaunch.DefaultModelDiscovery(messages)
	deps := setupDeps{
		modules:     available,
		prober:      liveProber(),
		forge:       liveForgeLink(messages),
		login:       execLogin,
		catalog:     liveCatalog(models),
		relist:      liveRelist(models),
		run:         execRunner,
		envPath:     envTarget(),
		abandonWait: abandonLimit,
		trialWait:   trialTimeout,
	}
	dir, err := resolveHost(messages, hostDir)
	if err != nil {
		return deps
	}
	manifest, err := os.ReadFile(filepath.Join(dir, manifestFile))
	if err != nil {
		return deps
	}
	if abs, absErr := filepath.Abs(dir); absErr == nil {
		dir = abs
	}
	deps.hostDir, deps.manifest, deps.binary = dir, manifest, runningBinary(dir)
	return deps
}

func runSetup(ctx context.Context, messages *clitext.Messages, errOut *errwriter.Writer, deps setupDeps, screen setupScreen) int {
	_, statErr := os.Stat(deps.envPath)
	model := newSetupModel(messages, deps, setupStart{ctx: ctx, getenv: envx.Getenv, screen: screen, envExists: statErr == nil})
	_, err := tea.NewProgram(model, tea.WithContext(ctx)).Run()
	model.abandon()
	if err != nil && !errors.Is(err, tea.ErrProgramKilled) {
		errOut.Println(causedFailure(messages, err, clitext.SetupFailed, clitext.Params{}))
		return 1
	}
	if model.install.cleanupErr != nil {
		errOut.Println(model.install.cleanupErr)
	}
	if model.install.err != nil || !model.install.trialsAnswered() {
		return 1
	}
	return 0
}

// FirstRun reports whether this machine has neither a settings file nor a host
// state yet, the case where a bare herrscher opens the setup.
func FirstRun() bool {
	for _, path := range []string{envTarget(), statedir.DefaultStatePath()} {
		if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
			return false
		}
	}
	return true
}
