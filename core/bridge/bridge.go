// Package bridge implements the bridge as a pure backend runner: the daemon hub
// owns all gateway I/O and feeds inputs over a control socket, the bridge runs
// the injected backend per turn and emits events back. The loop is
// model-agnostic: it never knows which backend responds.
package bridge

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/obs"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/compactwire"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/historywire"
	"github.com/Herrscherd/herrscher/core/probewire"
)

var (
	errNoHubSocket    = errors.New("bridge requires --hub-socket (pure-runner mode)")
	errNoApprovalWait = errors.New("bridge requires an approval wait (Options.ApprovalWait)")
)

// BackendFactory builds the model-edge backend for a resolved channel. It is
// injected so core stays free of any model-specific code: the binary supplies a
// factory closing over its chosen backend. The channel
// id is passed because a backend may key its session/process on it, and the
// channel can be created inside Run.
type BackendFactory func(channelID string) (contracts.Backend, error)

// ScopeResolver answers which memory project a prompt is about, having ensured
// that project's root exists. "" means "none of the ones I know", which the
// caller reads as "keep the scope you launched with".
type ScopeResolver interface {
	Resolve(ctx context.Context, prompt string) string
}

// Options configures one bridge run (parsed from CLI flags by the binary). In
// pure-runner mode the bridge only needs the channel to key its backend and the
// hub socket to dial; the progress level is decided host-side by the renderer.
type Options struct {
	Channel string
	// HubSocket selects pure-runner (hub) mode: the bridge dials this socket,
	// reads input/pick frames from the daemon hub, and emits turn events back.
	HubSocket string
	// Roster lists the agents this session may delegate to (optional). When nil or
	// empty, no delegation affordance is injected.
	Roster contracts.RosterProvider
	// Capabilities is the verb summary of the daemon supervising this bridge,
	// handed down at spawn (the bridge holds no registry of its own). Empty
	// injects no <capabilities> block.
	Capabilities string
	// SelfToolsBytes is the size of the herrscher MCP server's declarations the vendor sends with each turn, reported in the context sizes.
	SelfToolsBytes int
	// ContextDelta sends each host block only when it changed since the previous
	// turn, for a session whose backend keeps its history across turns. False sends
	// every block on every turn.
	ContextDelta bool
	// StablePrefix injects the blocks that do not change between turns (delegation,
	// capabilities, identity) before the ones that do (skills, memory), so the
	// vendor's prompt cache reuses the stable part. False keeps the historical order,
	// memory first.
	StablePrefix bool
	// Scope settles, on a session's first prompt, which memory project its conversation is about.
	Scope    ScopeResolver
	CanPin   func(project string) bool
	Governed func(project string) bool
	// LaunchProject is the memory project the session was created with, and
	// ProjectPinned says a human chose it rather than the host guessing from a
	// directory. Only a guess is ever revised.
	LaunchProject string
	ProjectPinned bool
	// MemoryAgent is the private memory root, carried so a re-rooted scope keeps
	// both halves of the tree instead of dropping the agent on the way.
	MemoryAgent string
	// OutboxRoot is the directory the host keeps the files of every turn in, and
	// OutboundMaxBytes the largest file a turn may send. An empty root means the
	// bridge takes no files from its backend.
	OutboxRoot       string
	OutboundMaxBytes int64
	ApprovalWait     time.Duration
	SkillsBudget     BudgetReader
	SkillsHidden     HiddenReader
	SkillsProjection Projection
	MemoryBudget     MemoryBudgetReader
	Log              *slog.Logger
}

// Run is the bridge entry point: a pure backend runner. It requires a hub socket
// (the daemon hub owns all gateway I/O) and drives the backend over it.
func Run(ctx context.Context, newBackend BackendFactory, orch contracts.Orchestrator, opts Options) error {
	if opts.HubSocket == "" {
		return errNoHubSocket
	}
	if opts.ApprovalWait <= 0 {
		return errNoApprovalWait
	}
	if starter, ok := orch.(interface{ Start(context.Context) }); ok {
		starter.Start(ctx)
	}
	return runHub(ctx, newBackend, orch, opts)
}

// RunUntilClosed serves compaction requests, history reads and prunes, and input turns until input closes or ctx ends.
func RunUntilClosed(ctx context.Context, log *slog.Logger, newBackend BackendFactory, orch contracts.Orchestrator, channel string, input <-chan contracts.Event, out chan<- contracts.Event) error {
	cwd, err := os.Getwd()
	if err != nil {
		cwd = "."
	}
	return RunUntilClosedIn(ctx, log, cwd, nil, nil, nil, newBackend, orch, channel, input, out)
}

func orStderr(log *slog.Logger) *slog.Logger {
	if log == nil {
		return obs.Stderr(false).With("component", "bridge")
	}
	return log
}

// RunUntilClosedIn is RunUntilClosed for a session whose skills live in dir rather than in the working directory.
func RunUntilClosedIn(ctx context.Context, log *slog.Logger, dir string, budget BudgetReader, hidden HiddenReader, recall MemoryBudgetReader, newBackend BackendFactory, orch contracts.Orchestrator, channel string, input <-chan contracts.Event, out chan<- contracts.Event) error {
	return RunUntilClosedInProjected(ctx, log, dir, budget, hidden, Projection{}, recall, newBackend, orch, channel, input, out)
}

// RunUntilClosedInProjected runs the session like RunUntilClosedIn, with its library skills projected by projection on every turn.
func RunUntilClosedInProjected(ctx context.Context, log *slog.Logger, dir string, budget BudgetReader, hidden HiddenReader, projection Projection, recall MemoryBudgetReader, newBackend BackendFactory, orch contracts.Orchestrator, channel string, input <-chan contracts.Event, out chan<- contracts.Event) error {
	log = orStderr(log)
	resp, err := newBackend(channel)
	if err != nil {
		return fmt.Errorf("backend: %w", err)
	}
	defer closeAndWarn(log, resp)

	var lang i18n.Language
	skill := newHiddenSkillSession(log, resp, dir, budget, hidden)
	skill.projection = projection
	aff := affordances{log: log, skillSess: skill, messages: skill.messages, memoryBudget: recall, lastTurn: &turnSizes{}}
	for {
		select {
		case event, open := <-input:
			if !open {
				return nil
			}
			if event.T == eventwire.EventLanguage {
				lang = languageOf(event.Value)
				continue
			}
			router := turnRouter{sink: channelSink{done: ctx.Done(), out: out}, backend: resp, orch: orch, aff: aff}
			if turnErr := router.route(ctx, event, lang); turnErr != nil {
				return turnErr
			}
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

type turnRouter struct {
	sink    contracts.EventSink
	backend contracts.Backend
	orch    contracts.Orchestrator
	ctrl    *turnController
	aff     affordances
	pin     *scopePin
}

func (r turnRouter) route(ctx context.Context, event contracts.Event, lang i18n.Language) error {
	switch event.T {
	case compactwire.EventRequest:
		runCompact(ctx, r.sink, r.backend, r.ctrl, r.aff.approvals, lang, event)
		r.aff.ledger.reset()
	case historywire.EventRead:
		runHistoryRead(ctx, r.sink, r.backend, r.ctrl, event)
	case probewire.EventProbe:
		runContextProbe(r.sink, r.aff, lang, event)
	case historywire.EventPrune:
		runHistoryPrune(ctx, r.sink, r.backend, r.ctrl, event)
		r.aff.ledger.reset()
	case eventwire.EventInput:
		eng, skillErr := r.aff.skillState()
		aff := r.aff
		aff.skillErr = skillErr
		return runOneTurn(ctx, r.sink, r.backend, r.orch, event, r.ctrl, eng, aff, r.pin, lang)
	}
	return nil
}

type channelSink struct {
	done <-chan struct{}
	out  chan<- contracts.Event
}

func (s channelSink) Emit(event contracts.Event) {
	select {
	case s.out <- event:
	case <-s.done:
	}
}
