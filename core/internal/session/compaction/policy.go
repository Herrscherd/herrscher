// Package compaction decides when the context of a session is compacted, runs the stages of a compaction,
// and says what came out of it.
package compaction

import (
	"context"
	"errors"
	"maps"
	"slices"
	"strings"
	"sync"

	"github.com/Herrscherd/herrscher-contracts/backend"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher-contracts/plugin"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/contextwindow"
)

// DefaultPercent is how full a context gets before it is compacted, when nobody chose.
const DefaultPercent = 92

// Warn tells the operator about a setting or a backend that does not do what it says.
type Warn func(cause error, key clitext.Key, params map[string]any)

// Settings is what a policy is built from.
type Settings struct {
	Messages      *clitext.Messages
	Percent       *int
	Stack         []string
	ContextLimits map[string]int
	Backends      []plugin.Plugin
	Compactors    []plugin.Plugin
	Getenv        func(string) string
	Warn          Warn
}

// Policy is how every session of the daemon compacts its context: when, through which stages, and which
// backends can. Its zero value never compacts.
type Policy struct {
	percent        int
	limits         contextwindow.Limits
	stack          []string
	plugins        map[string]backend.Compactor
	triggers       map[string]int
	backends       map[string]bool
	historyEditors map[string]bool
	warn           Warn
	portWarned     sync.Once
	historyWarned  sync.Once
}

// NewPolicy builds each stage of the stack, or says which one it cannot build.
func NewPolicy(ctx context.Context, settings Settings) (*Policy, error) {
	policy := &Policy{
		percent:        DefaultPercent,
		stack:          []string{backend.CompactStageBackend},
		plugins:        make(map[string]backend.Compactor),
		triggers:       make(map[string]int),
		backends:       make(map[string]bool),
		historyEditors: make(map[string]bool),
		warn:           settings.Warn,
	}
	if settings.Percent != nil {
		if err := backend.ValidateAutoCompactPercent(*settings.Percent); err != nil {
			return nil, settings.Messages.CausedFailure(i18n.English, err, clitext.CompactionAt, nil)
		}
		policy.percent = *settings.Percent
	}
	if err := config.ValidateCompactStack(settings.Stack); err != nil {
		return nil, settings.Messages.CausedFailure(i18n.English, err, clitext.CompactionStack, nil)
	}
	if len(settings.Stack) > 0 {
		policy.stack = settings.Stack
	}
	policy.readLimits(settings)
	policy.readBackends(settings.Backends)
	for _, name := range policy.stack {
		if name == backend.CompactStageBackend {
			continue
		}
		if err := policy.addStage(ctx, name, settings); err != nil {
			return nil, err
		}
	}
	return policy, nil
}

func (p *Policy) readLimits(settings Settings) {
	override := settings.Getenv(contextwindow.EnvVar())
	if err := contextwindow.CheckOverride(override); err != nil {
		p.warn(err, clitext.WarnContextLimitEnv, map[string]any{clitext.ParamName: contextwindow.EnvVar()})
	}
	for _, vendor := range slices.Sorted(maps.Keys(settings.ContextLimits)) {
		if !slices.ContainsFunc(settings.Backends, func(declared plugin.Plugin) bool { return strings.EqualFold(declared.Manifest.Kind, vendor) }) {
			p.warn(nil, clitext.WarnContextLimitUnknownVendor, map[string]any{clitext.ParamName: vendor})
		}
	}
	p.limits = contextwindow.NewLimits(override, settings.ContextLimits)
}

func (p *Policy) readBackends(backends []plugin.Plugin) {
	for index := range backends {
		manifest := &backends[index].Manifest
		p.backends[manifest.Kind] = p.backends[manifest.Kind] || manifest.Capabilities.Compactor
		p.historyEditors[manifest.Kind] = p.historyEditors[manifest.Kind] || manifest.Capabilities.HistoryEditor
	}
}

func (p *Policy) addStage(ctx context.Context, name string, settings Settings) error {
	compactor, err := pluginStage(ctx, name, settings)
	if err != nil {
		return settings.Messages.CausedFailure(i18n.English, err, clitext.CompactionStackNamed, map[string]any{clitext.ParamName: name})
	}
	if trigger, ok := compactor.(backend.StageTrigger); ok {
		percent := trigger.TriggerPercent()
		if err := backend.ValidateStageTriggerPercent(percent); err != nil {
			return settings.Messages.CausedFailure(i18n.English, err, clitext.CompactionStageTrigger, map[string]any{clitext.ParamName: name, "Percent": percent})
		}
		p.triggers[name] = percent
	}
	p.plugins[name] = compactor
	return nil
}

func pluginStage(ctx context.Context, name string, settings Settings) (backend.Compactor, error) {
	index := slices.IndexFunc(settings.Compactors, func(declared plugin.Plugin) bool { return declared.Manifest.Kind == name })
	if index < 0 {
		return nil, ErrNoPlugin
	}
	declared := &settings.Compactors[index]
	if declared.Compactor == nil {
		return nil, ErrNoFactory
	}
	cfg, err := plugin.Resolve(declared.Manifest.Config, settings.Getenv)
	if missing, ok := errors.AsType[*plugin.MissingSettingsError](err); ok {
		return nil, &SettingsError{Stage: name, Missing: missing}
	}
	if err != nil {
		return nil, err
	}
	compactor, err := declared.Compactor(ctx, cfg)
	if err != nil {
		return nil, err
	}
	if compactor == nil {
		return nil, ErrNilCompactor
	}
	return compactor, nil
}

// PercentFor returns when a session is compacted: at its own choice, or at the one of the daemon.
func (p *Policy) PercentFor(own *int) int {
	if own != nil {
		return *own
	}
	return p.percent
}

// LimitFor returns how many tokens fit in a context.
func (p *Policy) LimitFor(vendor string, window int) int {
	return p.limits.LimitFor(vendor, window)
}

// Stack returns the stages of a compaction, in the order they run.
func (p *Policy) Stack() []string {
	return slices.Clone(p.stack)
}

func (p *Policy) stageThreshold(name string, host int) int {
	own := p.triggers[name]
	if host == 0 || own == 0 || own >= host {
		return host
	}
	return own
}

func (p *Policy) warnNoHistoryPort(vendor string) {
	p.historyWarned.Do(func() {
		p.warn(nil, clitext.WarnHistoryPortMissing, map[string]any{clitext.ParamName: vendor})
	})
}

func (p *Policy) warnNoPort(vendor string) {
	p.portWarned.Do(func() {
		p.warn(nil, clitext.WarnCompactorPortMissing, map[string]any{clitext.ParamName: vendor})
	})
}
