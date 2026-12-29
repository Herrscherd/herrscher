package scope

import (
	"context"
	"os"
	"strconv"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/gateway"
	"github.com/Herrscherd/herrscher-contracts/plugin"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/envx"
)

// Setting keys of the launch scope. They are declared here rather than in the
// terminal plugin because two callers need the same answer: the plugin, which
// opens the default window, and the binary, which creates the session for
// `herrscher "<task>"` before any plugin is instantiated. A session opened one
// way has to learn exactly as much as one opened the other.
const (
	SetLearn      = "learn"
	SetExtractor  = "extractor"
	SetEvery      = "consolidate-every"
	SetMemAgent   = "memory-agent"
	SetProject    = "project"
	SetProjectPin = "project-pin"

	// PinAtLaunch is the project-pin value that takes the directory's answer as
	// final. Anything else means the session's first prompt may revise it.
	PinAtLaunch = "launch"

	defaultEvery = 10
)

// LaunchSettings declares what a launch can be told. Every one is optional and
// carries a default, so a build with no environment learns, under the project it
// is standing in, as itself.
func LaunchSettings() []contracts.Setting {
	settings := make([]contracts.Setting, 0, len(launchDeclarations()))
	for _, declaration := range launchDeclarations() {
		settings = append(settings, contracts.Setting{
			Key: declaration.key, Env: declaration.env, Default: declaration.defaultValue,
			Help: string(declaration.help),
		})
	}
	return settings
}

// LaunchHelp is the help catalog key of one launch setting, named by the
// environment variable that sets it.
type LaunchHelp struct {
	Env  string
	Help clitext.Key
}

// LaunchHelps lists the help catalog key of every launch setting.
func LaunchHelps() []LaunchHelp {
	helps := make([]LaunchHelp, 0, len(launchDeclarations()))
	for _, declaration := range launchDeclarations() {
		helps = append(helps, LaunchHelp{Env: declaration.env, Help: declaration.help})
	}
	return helps
}

type launchDeclaration struct {
	key          string
	env          string
	defaultValue string
	help         clitext.Key
}

func launchDeclarations() []launchDeclaration {
	return []launchDeclaration{
		{SetLearn, "TERMINAL_LEARN", "true", clitext.SettingTerminalLearn},
		{SetExtractor, "TERMINAL_EXTRACTOR", "default", clitext.SettingTerminalExtractor},
		{SetEvery, "TERMINAL_CONSOLIDATE_EVERY", strconv.Itoa(defaultEvery), clitext.SettingTerminalConsolidate},
		{SetMemAgent, "TERMINAL_MEMORY_AGENT", "tui", clitext.SettingTerminalMemoryAgent},
		{SetProject, "TERMINAL_PROJECT", "", clitext.SettingTerminalProject},
		{SetProjectPin, "TERMINAL_PROJECT_PIN", "first-turn", clitext.SettingTerminalProjectPin},
	}
}

// Launch is what a launch decided about the session it is about to open: where
// what it learns is filed, and whether that decision is final. A zero Launch is
// a session that records nothing, which is what TERMINAL_LEARN=false asks for.
type Launch struct {
	Project   string
	Agent     string
	Extractor string
	Every     int
	Pinned    bool
}

// LaunchFrom reads the decision out of a resolved plugin configuration.
func LaunchFrom(ctx context.Context, cfg contracts.PluginConfig) Launch {
	if !boolSetting(cfg, SetLearn, true) {
		return Launch{}
	}
	launch := Launch{
		Agent:     cfg.Get(SetMemAgent),
		Extractor: cfg.Get(SetExtractor),
		Every:     intSetting(cfg, SetEvery, defaultEvery),
	}
	if p := Name(cfg.Get(SetProject)); p != "" {
		launch.Project, launch.Pinned = p, true
		return launch
	}
	launch.Project = ProjectFromDir(ctx, cwd())
	launch.Pinned = launch.Project != "" && cfg.Get(SetProjectPin) == PinAtLaunch
	return launch
}

// LaunchFromEnv is LaunchFrom against the process environment, for the callers
// that run before any plugin is instantiated. A configuration that will not
// resolve leaves the session unscoped rather than failing the launch: not
// learning is a loss, not opening at all is a broken tool.
func LaunchFromEnv(ctx context.Context) Launch {
	cfg, err := plugin.Resolve(LaunchSettings(), envx.Getenv)
	if err != nil {
		return Launch{}
	}
	return LaunchFrom(ctx, cfg)
}

// Apply fills in the memory roots on a session spec, and nothing else: none of
// these fields places the session.
func (l Launch) Apply(spec *gateway.CreateSession) {
	spec.MemoryProject = l.Project
	spec.MemoryAgent = l.Agent
	spec.ProjectPinned = l.Pinned
	spec.Extractor = l.Extractor
	spec.ConsolidateEvery = l.Every
}

// Args is Apply for the callers that reach session create as a verb rather than
// as a struct. Empty when there is nothing to say.
func (l Launch) Args() []string {
	var args []string
	if l.Extractor == "" {
		return nil
	}
	if l.Project != "" {
		args = append(args, "--memory-project", l.Project)
	}
	if l.Agent != "" {
		args = append(args, "--memory-agent", l.Agent)
	}
	if l.Pinned {
		args = append(args, "--project-pinned")
	}
	args = append(args, "--extractor", l.Extractor)
	if l.Every > 0 {
		args = append(args, "--consolidate-every", strconv.Itoa(l.Every))
	}
	return args
}

func cwd() string {
	dir, err := os.Getwd()
	if err != nil {
		return ""
	}
	return dir
}

func boolSetting(cfg contracts.PluginConfig, key string, def bool) bool {
	enabled, err := strconv.ParseBool(strings.TrimSpace(cfg.Get(key)))
	if err != nil {
		return def
	}
	return enabled
}

func intSetting(cfg contracts.PluginConfig, key string, def int) int {
	count, err := strconv.Atoi(strings.TrimSpace(cfg.Get(key)))
	if err != nil || count < 0 {
		return def
	}
	return count
}
