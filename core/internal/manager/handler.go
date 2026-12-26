// Package manager runs the lifecycle of the sessions a chat channel hosts: creation,
// switching, budgets, renames and the commands that inspect them.
package manager

import (
	"context"
	"log/slog"
	"os"
	"sync"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/internal/session/launch"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/transcripts"
)

// Handler holds the dependencies the session/service/agent commands act on.
type Handler struct {
	log                   *slog.Logger
	clock                 func() time.Time
	d                     channelAdmin
	td                    channelAdmin
	gatewayAdmins         map[string]contracts.ChannelAdmin
	notices               noticeRouter
	projects              projectChanges
	sup                   supervisor
	wt                    Worktrees
	fg                    forges
	agents                agentStore
	st                    *state.State
	mcpSource             MCPSourceOf
	messages              *clitext.Messages
	launch                *launch.Chooser
	defaultGateways       []string
	partDir               string
	folds                 *transcripts.Cache
	seed                  func(name, task string) bool
	refuseSeed            func(name, task string)
	sessionClaim          func(name string) (release func(), ok bool)
	sessionStart          func(name string) (release func(), ok bool)
	retireProjection      func(ctx context.Context, session string) ([]string, error)
	projectionRetireBound time.Duration
	gate                  func(vendor string) (grain, why string)
	trackedConsent        func(ctx context.Context, session, rel string, ask bool) bool
	trackedQuestions      agent.TrackedQuestions
	hs                    Hosts
	workspaces            agent.Workspaces
	language              func() i18n.Language
	writes                WriteTracker
	mcpSlot               chan struct{}
	mcpSlotOnce           sync.Once
	mcpBudget             time.Duration
}

// SetHosts wires the placement resolver. Without it every session is local,
// which is exactly what herrscher did before hosts existed.
func (h *Handler) SetHosts(hs Hosts) { h.hs = hs }

// SetWorkspaces wires how this daemon prepares the workspaces of its local sessions, the operator's self tools switch included.
func (h *Handler) SetWorkspaces(workspaces agent.Workspaces) { h.workspaces = workspaces }

func (h *Handler) worktreesOn(hostName string) (Worktrees, string, error) {
	if hostName == "" || h.hs == nil {
		if hostName != "" {
			return nil, "", h.noHostRegistered(hostName)
		}
		return h.wt, h.st.WorkspaceRoot(), nil
	}
	worktrees, err := h.hs.Worktrees(hostName)
	if err != nil {
		return nil, "", err
	}
	workspaceRoot, err := h.hs.Workspace(hostName)
	if err != nil {
		return nil, "", err
	}
	return worktrees, workspaceRoot, nil
}

// MCPOperationTimeout bounds one MCP change, from the wait for its slot to the refresh of the sessions it touches.
const MCPOperationTimeout = 2 * time.Minute

// MCPRefreshMargin is the room a caller leaves past MCPOperationTimeout, so the cut of the operation itself answers before the caller's own cut.
const MCPRefreshMargin = 30 * time.Second

const mcpRollbackTimeout = 2 * time.Minute

func (h *Handler) mcpOperationContext(ctx context.Context) (context.Context, context.CancelFunc) {
	budget := h.mcpBudget
	if budget == 0 {
		budget = MCPOperationTimeout
	}
	return context.WithTimeout(ctx, budget)
}

func mcpRollbackContext(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.WithoutCancel(ctx), mcpRollbackTimeout)
}

func (h *Handler) mcpSemaphore() chan struct{} {
	h.mcpSlotOnce.Do(func() { h.mcpSlot = make(chan struct{}, 1) })
	return h.mcpSlot
}

type mcpSlotKey struct{}

type mcpHold struct {
	slot chan struct{}
	held bool
}

func (h *Handler) enterMCP(ctx context.Context) (context.Context, func(), error) {
	ctx, cancel := h.mcpOperationContext(ctx)
	slot := h.mcpSemaphore()
	select {
	case slot <- struct{}{}:
		hold := &mcpHold{slot: slot, held: true}
		return context.WithValue(ctx, mcpSlotKey{}, hold), func() {
			if hold.held {
				hold.held = false
				<-slot
			}
			cancel()
		}, nil
	case <-ctx.Done():
		cancel()
		return nil, nil, h.failure(clitext.HostErrMCPBusy, nil, ErrMCPBusy)
	}
}

func (h *Handler) yieldMCPSlot(ctx context.Context, wait func()) bool {
	hold, held := ctx.Value(mcpSlotKey{}).(*mcpHold)
	if !held || !hold.held {
		wait()
		return true
	}
	hold.held = false
	<-hold.slot
	wait()
	select {
	case hold.slot <- struct{}{}:
		hold.held = true
		return true
	case <-ctx.Done():
		return false
	}
}

// SetTrackedConsent wires the operator's answer to the regeneration of a provider file git tracks.
func (h *Handler) SetTrackedConsent(consent func(ctx context.Context, session, rel string, ask bool) bool) {
	h.trackedConsent = consent
}

func (h *Handler) withTrackedConsent(ctx context.Context, session string) context.Context {
	if h.trackedConsent == nil {
		return ctx
	}
	return agent.WithTrackedConsent(ctx, agent.TrackedGate{
		Consent: func(ctx context.Context, rel string, ask bool) bool {
			return h.trackedConsent(ctx, session, rel, ask)
		},
		Questions: &h.trackedQuestions,
		Pause:     h.yieldMCPSlot,
	})
}

func (h *Handler) materializeOn(ctx context.Context, hostName string, profile agent.Agent, worktreePath string) error {
	if hostName == "" || h.hs == nil {
		return h.workspaces.Materialize(ctx, profile, worktreePath, agent.SelfBin())
	}
	return h.hs.Materialize(ctx, hostName, profile, worktreePath)
}

// SetLanguageSource wires where the operator language the messages of the session verbs render in is read. It falls back to English when undefined.
func (h *Handler) SetLanguageSource(source func() i18n.Language) { h.language = source }

func (h *Handler) currentLanguage() i18n.Language {
	if h.language == nil {
		return i18n.English
	}
	return i18n.Resolve(h.language())
}

func (h *Handler) text(key clitext.Key, params clitext.Params) string {
	return h.textIn(h.currentLanguage(), key, params)
}

func (h *Handler) textIn(lang i18n.Language, key clitext.Key, params clitext.Params) string {
	text, err := h.messages.Text(lang, key, params)
	if err != nil {
		h.log.Error("render operator text", "key", key, "err", err)
		return string(key)
	}
	return text
}

func (h *Handler) noticeLanguage(raw string) i18n.Language {
	lang, err := i18n.ParseLanguage(raw)
	if err != nil {
		return h.currentLanguage()
	}
	return lang
}

func (h *Handler) gateReason(gate approvalGate) string {
	if gate.why != "" {
		return gate.why
	}
	return h.text(clitext.SessionApprovalsNoChannel, nil)
}

// SetSessionClaim wires the turn slot of a session: a runtime switch holds it from its check until the new runtime is started, and a refused claim means a turn or a queued message is waiting; nil skips the claim.
func (h *Handler) SetSessionClaim(fn func(name string) (release func(), ok bool)) {
	h.sessionClaim = fn
}

// SetSessionStart wires the start guard of a session: a start the operator asks for holds it while the session comes up, and a refused guard means an account change or a runtime switch holds the session; nil skips the guard.
func (h *Handler) SetSessionStart(fn func(name string) (release func(), ok bool)) {
	h.sessionStart = fn
}

// SetGateResolver wires the per-vendor approval granularity, read by the host
// from the compiled backends' manifests. Until it is set, every vendor reports
// that it enforces nothing, which is the only truthful answer a daemon with
// nothing to ask can give.
func (h *Handler) SetGateResolver(fn func(vendor string) (grain, why string)) { h.gate = fn }

type approvalGate struct {
	enforced bool
	why      string
}

// GateResolver reports the approval grain of a vendor's backend ("tool" when the host's hook sees every call) and why.
type GateResolver func(vendor string) (grain, why string)

func (h *Handler) gateFor(vendor string) approvalGate {
	return gateOf(h.gate, vendor)
}

func gateOf(resolve GateResolver, vendor string) approvalGate {
	if resolve == nil {
		return approvalGate{why: "this daemon was built without a way to tell what its backends enforce"}
	}
	grain, why := resolve(vendor)
	return approvalGate{enforced: grain == "tool", why: why}
}

func vendorLabel(vendor string) string {
	if vendor == "" {
		return "this backend"
	}
	return vendor
}

// NewHandler builds a Handler. chooser decides what each session runs on. partDir is the directory under
// which per-session participant journals live (participants/<name>.log). agents
// owns the durable agent homes used to provision sessions. mcpSource gives the
// MCP servers of each session it provisions. folds is the transcript reader it
// shares with every other view of the sessions.
func NewHandler(messages *clitext.Messages, d channelAdmin, sup supervisor, wt Worktrees, fg forges, agents agentStore, st *state.State, chooser *launch.Chooser, partDir string, defaultGateways []string, mcpSource MCPSourceOf, folds *transcripts.Cache) *Handler {
	return &Handler{clock: time.Now, projectionRetireBound: SkillProjectionRetireBound, log: obs.NewLogger(os.Stderr, slog.LevelInfo), messages: messages, d: d, sup: sup, wt: wt, fg: fg, agents: agents, st: st, mcpSource: mcpSource, launch: chooser, partDir: partDir, defaultGateways: defaultGateways, folds: folds}
}

// SetTerminalAdmin wires the channel admin of the terminal-only sessions.
func (h *Handler) SetTerminalAdmin(td channelAdmin) { h.td = td }

// SetGatewayAdmins wires the channel admin of each running gateway kind. A
// session that adopted a conversation of its one gateway is announced and named
// through that gateway, never through the home gateway, and gets no banner when
// that gateway is not running.
func (h *Handler) SetGatewayAdmins(admins map[string]contracts.ChannelAdmin) {
	h.gatewayAdmins = admins
}

// SetProjectChanges wires the announcement of a session that changes its project, to its gateways and to the events socket.
func (h *Handler) SetProjectChanges(changes projectChanges) { h.projects = changes }

// SetForges gives the handler the forge connections that serve the forge commands.
func (h *Handler) SetForges(fg forges) { h.fg = fg }

// PartDir returns the participants journal directory (used by tests/wiring).
func (h *Handler) PartDir() string { return h.partDir }

// SetSeeder wires the live-session seed injector (host.Seed). The daemon calls
// this; the operator CLI leaves it nil (switch --handoff none still works).
func (h *Handler) SetSeeder(fn func(name, task string) bool) { h.seed = fn }

// SetSeedRefusal wires the announcement of a seed that no attempt delivered, called once after the last attempt.
func (h *Handler) SetSeedRefusal(fn func(name, task string)) { h.refuseSeed = fn }
