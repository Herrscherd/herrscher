package manage

import (
	"context"
	"errors"
	"flag"
	"maps"
	"os"
	"path/filepath"
	"slices"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/envx"
	"github.com/Herrscherd/herrscher/core/host"
	"github.com/Herrscherd/herrscher/core/localized"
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

// SetupCmd configures the host. On a terminal it opens the interactive setup:
// it picks the modules, configures each of them (signing in where one
// asks for it), writes the settings and, on a source host, rewrites plugins.go and
// rebuilds. An optional section name opens that screen directly; an existing
// settings file opens the dashboard. With --yes or a stack flag it composes the
// stack without prompting, which is the path for scripts.
func SetupCmd(ctx context.Context, messages *clitext.Messages, hostMessages *host.Messages, args []string) int {
	if len(args) > 0 && args[0] == setupCheckVerb {
		return setupCheckCmd(ctx, messages, hostMessages, args[1:])
	}
	if len(args) > 0 && args[0] == setupScreenVerb {
		return setupScreenCmd(ctx, messages, args[1:])
	}
	out, errOut := errwriter.New(os.Stdout), errwriter.New(os.Stderr)
	terminal := isTerminal(os.Stdin) && isTerminal(os.Stdout)
	return errwriter.Finish(setupHost(ctx, messages, hostMessages, availableModules(), out, errOut, terminal, args), out, errOut)
}

func setupHost(ctx context.Context, messages *clitext.Messages, hostMessages *host.Messages, available setupModules, out, errOut *errwriter.Writer, terminal bool, args []string) int {
	flags := flag.NewFlagSet("setup", flag.ContinueOnError)
	usageFlags(flags, messages, clitext.SetupUsage, clitext.Params{clitext.ParamName: sectionList(available)})
	hostDir := flags.String("host", "", msg(messages, clitext.ManageFlagHost, nil))
	noBuild := flags.Bool("no-build", false, msg(messages, clitext.ManageFlagSetupNoBuild, nil))
	noTrial := flags.Bool("no-trial", false, msg(messages, clitext.ManageFlagSetupNoTrial, nil))
	list := flags.Bool("list", false, msg(messages, clitext.ManageFlagList, nil))
	yes := flags.Bool("yes", false, msg(messages, clitext.ManageFlagSetupYes, nil))
	kinds := make(map[string]*string, len(categories()))
	for _, cat := range categories() {
		kinds[cat] = flags.String(cat, available.recommendedKind(cat), msg(messages, clitext.ManageFlagCategory, clitext.Params{clitext.ParamCategory: cat}))
	}
	var extras multiFlag
	flags.Var(&extras, "with", msg(messages, clitext.ManageFlagWith, nil))
	if err := flags.Parse(args); err != nil {
		return parseExit(err)
	}

	if *list {
		writeCatalog(messages, out, available)
		return 0
	}
	if *hostDir != "" {
		if _, err := resolveHost(messages, *hostDir); err != nil {
			errOut.Println(err)
			return exitUsage
		}
	}
	stack := *yes || stackFlagsSet(flags)
	if err := checkSetupMode(messages, flags, stack); err != nil {
		errOut.Println(err)
		return exitUsage
	}
	if stack {
		choices := make(map[string]string, len(kinds))
		for cat, kind := range kinds {
			choices[cat] = *kind
		}
		return composeStack(ctx, messages, out, errOut, stackOptions{modules: available, hostDir: *hostDir, noBuild: *noBuild, noTrial: *noTrial, choices: choices, extras: extras})
	}
	screen, err := setupEntry(messages, available, flags.Args())
	if err != nil {
		errOut.Println(err)
		return exitUsage
	}
	if !terminal {
		errOut.Println(failure(messages, errNeedsTerminal, clitext.SetupNeedsTerminal, nil))
		return 1
	}
	deps := liveDeps(messages, hostMessages, available, *hostDir)
	return runSetup(ctx, messages, errOut, deps, screen)
}

func checkSetupMode(messages *clitext.Messages, flags *flag.FlagSet, stack bool) error {
	if stack {
		if flags.NArg() > 0 {
			return failure(messages, errStackTakesNoSection, clitext.SetupStackTakesNoSection, clitext.Params{clitext.ParamName: flags.Arg(0)})
		}
		return nil
	}
	var stackOnly string
	flags.Visit(func(given *flag.Flag) {
		if stackOnly == "" && (given.Name == "no-build" || given.Name == "no-trial") {
			stackOnly = given.Name
		}
	})
	if stackOnly != "" {
		return failure(messages, errStackFlagNeedsYes, clitext.SetupStackFlagNeedsYes, clitext.Params{clitext.ParamName: stackOnly})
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

func liveDeps(messages *clitext.Messages, hostMessages *host.Messages, available setupModules, hostDir string) setupDeps {
	models := host.DefaultModelDiscovery(hostMessages)
	deps := setupDeps{
		modules:     available,
		prober:      liveProber(),
		forge:       liveForgeLink(),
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
	for _, path := range []string{envTarget(), host.DefaultStatePath()} {
		if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
			return false
		}
	}
	return true
}
