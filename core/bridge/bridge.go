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
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/backend"
	"github.com/Herrscherd/herrscher-contracts/gateway"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher-contracts/memory"
	"github.com/Herrscherd/herrscher/core/internal/obs"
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
type BackendFactory func(channelID string) (backend.Backend, error)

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
	Budgets          Budgets
	Skills           Skills
	MCPCalls         MCPCallSink
	Log              *slog.Logger
}

// Run is the bridge entry point: a pure backend runner. It requires a hub socket
// (the daemon hub owns all gateway I/O) and drives the backend over it.
func Run(ctx context.Context, newBackend BackendFactory, orch memory.Orchestrator, opts Options) error {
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

func orStderr(log *slog.Logger) *slog.Logger {
	if log == nil {
		return obs.Stderr(false).With("component", "bridge")
	}
	return log
}

// Session is a session run in this process: the channel it answers, the directory it works in, and what its agent is offered there.
type Session struct {
	Channel  string
	Dir      string
	Budgets  Budgets
	Skills   Skills
	MCPCalls MCPCallSink
}

// RunUntilClosed serves the compaction requests, the history reads and prunes, and the input turns of session until input closes or ctx ends.
func RunUntilClosed(ctx context.Context, log *slog.Logger, session Session, newBackend BackendFactory, orch memory.Orchestrator, input <-chan contracts.Event, out chan<- contracts.Event) error {
	log = orStderr(log)
	learned := session.Skills.projectLearned(ctx, log, orch, session.Dir)
	resp, err := newBackend(session.Channel)
	if err != nil {
		return fmt.Errorf("backend: %w", err)
	}
	defer closeAndWarn(log, resp)

	var lang i18n.Language
	skill := newSkillSession(log, resp, session.Dir, session.Budgets, session.Skills)
	skill.learned = learned
	aff := affordances{log: log, skillSess: skill, mcpCalls: session.MCPCalls, messages: skill.messages, memoryBudget: session.Budgets.recallReader(skill.messages), lastTurn: &turnSizes{}}
	for {
		select {
		case event, open := <-input:
			if !open {
				return nil
			}
			if language, isLanguage := event.Body.(contracts.LanguageEvent); isLanguage {
				lang = languageOf(language.Language)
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
	sink    gateway.EventSink
	backend backend.Backend
	orch    memory.Orchestrator
	ctrl    *turnController
	aff     affordances
	pin     *scopePin
}

func (r turnRouter) route(ctx context.Context, event contracts.Event, lang i18n.Language) error {
	switch body := event.Body.(type) {
	case contracts.CompactEvent:
		runCompact(ctx, r.sink, r.backend, r.ctrl, r.aff.approvals, lang, body)
		r.aff.ledger.reset()
	case contracts.HistoryReadEvent:
		runHistoryRead(ctx, r.sink, r.backend, r.ctrl, body)
	case contracts.ContextProbeEvent:
		runContextProbe(r.sink, r.aff, lang, body)
	case contracts.HistoryPruneEvent:
		runHistoryPrune(ctx, r.sink, r.backend, r.ctrl, body)
		r.aff.ledger.reset()
	case contracts.InputEvent:
		eng, skillErr := r.aff.skillState()
		aff := r.aff
		aff.skillErr = skillErr
		return runOneTurn(ctx, r.sink, r.backend, r.orch, event, body, r.ctrl, eng, aff, r.pin, lang)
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
