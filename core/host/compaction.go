package host

import (
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"slices"
	"strings"
	"sync"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/contextwindow"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/localized"
)

const (
	defaultCompactPercent = 92
	percentScale          = 100
	noticeTimeout         = 10 * time.Second
	noticeQueueCapacity   = 32
)

type compactUnavailableError struct {
	cause  error
	reason string
}

func (e compactUnavailableError) Error() string {
	return e.reason
}

func (e compactUnavailableError) Unwrap() error {
	return e.cause
}

func (e compactUnavailableError) Notice() contracts.Notice {
	return contracts.Notice{Code: contracts.CodeCompactUnavailable, Args: []contracts.Arg{contracts.Text("Reason", e.reason)}}
}

func unsupportedCompaction(session, vendor string) error {
	return compactUnavailableError{
		cause:  errCompactUnsupported,
		reason: fmt.Sprintf("session %q runs %q: its backend does not implement Compactor", session, vendor),
	}
}

func queueFullCompaction(session string) error {
	return compactUnavailableError{
		cause:  errCompactQueueFull,
		reason: fmt.Sprintf("session %q: the turn queue is full, the compaction was not queued", session),
	}
}

var (
	errCompactUnsupported     = localized.NewSentinel(clitext.HostFaultCompactUnsupported, "its backend does not implement Compactor")
	errBridgeGone             = localized.NewSentinel(clitext.HostFaultBridgeGone, "the bridge closed during a compaction")
	errHistoryTimeout         = localized.NewSentinel(clitext.HostFaultHistoryTimeout, "the bridge did not answer a history call in time")
	errCompactionTimeout      = localized.NewSentinel(clitext.HostFaultCompactionTimeout, "the compaction did not finish in time")
	errTooManyEdits           = localized.NewSentinel(clitext.HostFaultTooManyEdits, "the compaction would edit too many tool calls at once and edits none of them")
	errNoCompactorFactory     = localized.NewSentinel(clitext.HostFaultNoCompactorFactory, "is a compactor plugin but provides no Compactor factory")
	errNilCompactor           = localized.NewSentinel(clitext.HostFaultNilCompactor, "its Compactor factory returned no stage")
	errNoCompactorPlugin      = localized.NewSentinel(clitext.HostFaultNoCompactorPlugin, "no compactor plugin is registered under this name")
	errCompactQueueFull       = localized.NewSentinel(clitext.HostFaultCompactQueueFull, "the turn queue is full, the compaction was not queued")
	errTurnQueueFull          = localized.NewSentinel(clitext.HostFaultTurnQueueFull, "the turn queue filled up before the bridge answered")
	errTurnQueueFullAfterSend = localized.NewSentinel(clitext.HostFaultTurnQueueFullAfterSend, "the turn queue filled up after the request was handed to the bridge, which may have applied it")
)

type compactorSettingsError struct {
	stage   string
	missing *contracts.MissingSettingsError
}

func (e compactorSettingsError) Error() string {
	return e.missing.Error()
}

func (e compactorSettingsError) Unwrap() error {
	return e.missing
}

func (e compactorSettingsError) Notice() contracts.Notice {
	return contracts.Notice{Code: contracts.CodeSettingMissing, Args: []contracts.Arg{contracts.Text("Settings", strings.Join(e.missing.Missing, ", "))}}
}

type compactionPolicy struct {
	messages       *clitext.Messages
	percent        int
	limits         contextwindow.Limits
	names          []string
	plugins        map[string]contracts.Compactor
	triggers       map[string]int
	backends       map[string]bool
	historyEditors map[string]bool
	warnOnce       *sync.Once
	historyOnce    *sync.Once
	warn           func(cause error, key clitext.Key, params map[string]any)
}

func newCompactionPolicy(ctx context.Context, messages *clitext.Messages, lang languageSource, warn io.Writer, percent *int, names []string, perVendor map[string]int) (compactionPolicy, error) {
	policy := compactionPolicy{
		messages:       messages,
		percent:        defaultCompactPercent,
		names:          []string{contracts.CompactStageBackend},
		plugins:        make(map[string]contracts.Compactor),
		triggers:       make(map[string]int),
		backends:       make(map[string]bool),
		historyEditors: make(map[string]bool),
		warnOnce:       &sync.Once{},
		historyOnce:    &sync.Once{},
		warn: func(cause error, key clitext.Key, params map[string]any) {
			warnLiveCaused(messages, warn, lang, cause, key, params)
		},
	}
	if percent != nil {
		if err := contracts.ValidateAutoCompactPercent(*percent); err != nil {
			return compactionPolicy{}, messages.CausedFailure(i18n.English, err, clitext.CompactionAt, nil)
		}
		policy.percent = *percent
	}
	if err := config.ValidateCompactStack(names); err != nil {
		return compactionPolicy{}, messages.CausedFailure(i18n.English, err, clitext.CompactionStack, nil)
	}
	if len(names) > 0 {
		policy.names = names
	}
	warnInvalidContextLimit(policy.warn, os.Getenv(contextwindow.EnvVar()))
	policy.limits = contextwindow.NewLimits(os.Getenv(contextwindow.EnvVar()), perVendor)
	backends := contracts.Default.Backends()
	kinds := make([]string, 0, len(backends))
	for index := range backends {
		kind := backends[index].Manifest.Kind
		kinds = append(kinds, kind)
		capabilities := backends[index].Manifest.Capabilities
		if capabilities.Compactor {
			policy.backends[kind] = true
		}
		if capabilities.HistoryEditor {
			policy.historyEditors[kind] = true
		}
	}
	warnUnknownContextLimits(policy.warn, perVendor, kinds)
	for _, name := range policy.names {
		if name == contracts.CompactStageBackend {
			continue
		}
		if err := policy.addStage(ctx, name); err != nil {
			return compactionPolicy{}, err
		}
	}
	return policy, nil
}

func (p *compactionPolicy) addStage(ctx context.Context, name string) error {
	compactor, err := customStage(ctx, name, os.Getenv)
	if err != nil {
		return p.messages.CausedFailure(i18n.English, err, clitext.CompactionStackNamed, map[string]any{clitext.ParamName: name})
	}
	if trigger, ok := compactor.(contracts.StageTrigger); ok {
		percent := trigger.TriggerPercent()
		if err := contracts.ValidateStageTriggerPercent(percent); err != nil {
			return p.messages.CausedFailure(i18n.English, err, clitext.CompactionStageTrigger, map[string]any{clitext.ParamName: name, "Percent": percent})
		}
		if percent != 0 {
			p.triggers[name] = percent
		}
	}
	p.plugins[name] = compactor
	return nil
}

func warnInvalidContextLimit(warn func(cause error, key clitext.Key, params map[string]any), raw string) {
	if err := contextwindow.CheckOverride(raw); err != nil {
		warn(err, clitext.WarnContextLimitEnv, map[string]any{clitext.ParamName: contextwindow.EnvVar()})
	}
}

func warnUnknownContextLimits(warn func(cause error, key clitext.Key, params map[string]any), perVendor map[string]int, kinds []string) {
	for _, vendor := range slices.Sorted(maps.Keys(perVendor)) {
		if !slices.ContainsFunc(kinds, func(kind string) bool { return strings.EqualFold(kind, vendor) }) {
			warn(nil, clitext.WarnContextLimitUnknownVendor, map[string]any{clitext.ParamName: vendor})
		}
	}
}

func customStage(ctx context.Context, name string, getenv func(string) string) (contracts.Compactor, error) {
	plugins := contracts.Default.Compactors()
	for index := range plugins {
		plugin := &plugins[index]
		if plugin.Manifest.Kind != name {
			continue
		}
		if plugin.Compactor == nil {
			return nil, errNoCompactorFactory
		}
		cfg, err := contracts.Resolve(plugin.Manifest.Config, getenv)
		if missing, ok := errors.AsType[*contracts.MissingSettingsError](err); ok {
			return nil, compactorSettingsError{stage: name, missing: missing}
		}
		if err != nil {
			return nil, err
		}
		compactor, err := plugin.Compactor(ctx, cfg)
		if err != nil {
			return nil, err
		}
		if compactor == nil {
			return nil, errNilCompactor
		}
		return compactor, nil
	}
	return nil, errNoCompactorPlugin
}

func (p *compactionPolicy) percentFor(sess state.Session) int {
	if sess.CompactPercent != nil {
		return *sess.CompactPercent
	}
	return p.percent
}

func (p *compactionPolicy) supports(vendor string) bool {
	return p.backends[vendor]
}

func (p *compactionPolicy) editsHistory(vendor string) bool {
	return p.historyEditors[vendor]
}

func (p *compactionPolicy) warnNoHistoryPort(vendor string) {
	p.historyOnce.Do(func() {
		p.warn(nil, clitext.WarnHistoryPortMissing, map[string]any{clitext.ParamName: vendor})
	})
}

func (p *compactionPolicy) warnNoPort(vendor string) {
	p.warnOnce.Do(func() {
		p.warn(nil, clitext.WarnCompactorPortMissing, map[string]any{clitext.ParamName: vendor})
	})
}
