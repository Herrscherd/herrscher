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
	"github.com/Herrscherd/herrscher/core/internal/mcpregistry"
	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/transcripts"
	"github.com/Herrscherd/herrscher/core/localized"
	"github.com/Herrscherd/herrscher/core/vault"
)

// Handler holds the dependencies the session/service/agent commands act on.
// Commands (commands.go) turns its methods into declared contracts.Cmd values
// the CLI dispatches.
type Handler struct {
	log                *slog.Logger
	accountCheckBound  time.Duration
	d                  channelAdmin
	td                 channelAdmin
	gatewayAdmins      map[string]contracts.ChannelAdmin
	fallback           accountFallback
	outage             vendorOutage
	notices            noticeRouter
	projects           projectChanges
	sup                supervisor
	wt                 Worktrees
	fg                 forges
	up                 updater
	agents             agentStore
	botTokens          botTokens
	knownHost          func(name string) bool
	st                 *state.State
	mcpKeeper          *mcpregistry.Keeper
	mcpSource          func(ctx context.Context, st *state.State, keeper *mcpregistry.Keeper, scope mcpregistry.Scope) agent.MCPSource
	messages           *clitext.Messages
	defaultCmd         string
	defaultGateways    []string
	partDir            string
	folds              *transcripts.Cache
	resolveVendor      func(vendor, modelID, cmd string) (string, error)
	coord              coordinationReader
	turns              turnReader
	seed               func(name, task string) bool
	refuseSeed         func(name, task string)
	validateModel      func(vendor, modelID string) error
	modelOwner         func(modelID string) (string, error)
	validateEffort     func(cmd, modelID, effort string) error
	validateAccount    func(vendor, profile string) error
	vendorInstalled    func(vendor string) bool
	sessionClaim       func(name string) (release func(), ok bool)
	sessionStart       func(name string) (release func(), ok bool)
	validateConnection func(ctx context.Context, vendor, connID string) error
	gate               func(vendor string) (grain, why string)
	trackedConsent     func(ctx context.Context, session, rel string, ask bool) bool
	trackedQuestions   agent.TrackedQuestions
	gatewayOnly        func() bool
	defaultModel       string
	vendorDefault      func(vendor string) string
	hs                 Hosts
	workspaces         agent.Workspaces
	remoteBackend      bool
	langMu             sync.RWMutex
	lang               i18n.Language
	defaultLang        i18n.Language
	onLanguage         func(i18n.Language)
	writes             WriteTracker
	mcpSlot            chan struct{}
	mcpSlotOnce        sync.Once
	mcpBudget          time.Duration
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
const MCPRefreshMargin = state.DeskAnswerMargin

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

// SetLanguage wires the operator language the messages of the session verbs
// render in. An undefined language falls back to English.
func (h *Handler) SetLanguage(lang i18n.Language) {
	h.langMu.Lock()
	defer h.langMu.Unlock()
	h.lang = i18n.Resolve(lang)
}

func (h *Handler) currentLanguage() i18n.Language {
	h.langMu.RLock()
	defer h.langMu.RUnlock()
	return h.lang
}

func (h *Handler) defaultLanguage() i18n.Language {
	h.langMu.RLock()
	defer h.langMu.RUnlock()
	return h.defaultLang
}

// OnLanguageChange registers the callback told each time /set lang changes the operator language.
func (h *Handler) OnLanguageChange(notify func(i18n.Language)) {
	h.langMu.Lock()
	defer h.langMu.Unlock()
	h.onLanguage = notify
}

// SetDefaultLanguage wires the language /set lang restores when it is given auto or nothing.
func (h *Handler) SetDefaultLanguage(lang i18n.Language) {
	h.langMu.Lock()
	defer h.langMu.Unlock()
	h.defaultLang = i18n.Resolve(lang)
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

// SetDefaultModel wires the operator's configured default. It is a fallback,
// never an override: an explicit --model always wins.
func (h *Handler) SetDefaultModel(id string) { h.defaultModel = id }

// SetVendorDefaultModel wires the per-vendor default model lookup.
func (h *Handler) SetVendorDefaultModel(fn func(vendor string) string) { h.vendorDefault = fn }

type fallbackModel struct {
	source string
	id     string
}

func (h *Handler) resolveModel(modelID, vendor, agentModel string, cmdExplicit bool) string {
	if modelID != "" || cmdExplicit {
		return modelID
	}
	candidates := []fallbackModel{
		{source: "agent", id: agentModel},
		{source: "vendor", id: h.vendorDefaultFor(vendor)},
		{source: "global", id: h.defaultModel},
	}
	for _, candidate := range candidates {
		if candidate.id == "" {
			continue
		}
		if vendor != "" {
			if err := h.checkModel(vendor, candidate.id); err != nil {
				if candidate.source != "global" {
					h.log.Warn("default model skipped, it does not fit the vendor", "source", candidate.source, "model", candidate.id, "vendor", vendor, "err", err)
				}
				continue
			}
		}
		return candidate.id
	}
	return ""
}

func (h *Handler) vendorDefaultFor(vendor string) string {
	if vendor == "" || h.vendorDefault == nil {
		return ""
	}
	return h.vendorDefault(vendor)
}

func (h *Handler) agentDefaults(name string) (string, string) {
	if name == "" || h.agents == nil {
		return "", ""
	}
	profile, ok := h.agents.Get(name)
	if !ok {
		return "", ""
	}
	return profile.Model, profile.Backend
}

// SetGatewayOnly wires the active route policy. Under gateway-only every turn
// must run on the product's account, so the two ways of escaping the catalog
// have to be closed at the command:
//
//   - an explicit `cmd` is a free-form argv the catalog never sees. It can name
//     any binary and any `--model`, so it bills our account for something the
//     operator never selected, and it bypasses the policy outright.
//   - no `model` at all skips the catalog lookup entirely, so the spawn gets no
//     gateway environment and runs on the machine's own vendor login, silently,
//     while the session reads as gateway-routed.
//
// Both are legitimate on the internal build, where the machine's own login IS
// the intended account. This is why the check is policy-gated rather than
// unconditional.
func (h *Handler) SetGatewayOnly(fn func() bool) { h.gatewayOnly = fn }

func (h *Handler) checkSpawnSource(cmdExplicit bool, modelID string) error {
	if h.gatewayOnly == nil || !h.gatewayOnly() {
		return nil
	}
	if cmdExplicit {
		return ErrExplicitCmdRefused
	}
	if modelID == "" {
		return ErrModelRequired
	}
	return nil
}

// SetModelValidator wires the catalog check applied to `--vendor`/`--model` on
// session create/switch, so a typo, a policy-excluded id, or a vendor that does
// not own the model fails at the command instead of much later, as an opaque
// spawn failure, or worse, as a turn silently run on the machine's own login.
func (h *Handler) SetModelValidator(fn func(vendor, modelID string) error) { h.validateModel = fn }

// SetVendorInstalled wires the check that a provider named by a switch is installed on this host; nil skips the check.
func (h *Handler) SetVendorInstalled(fn func(vendor string) bool) { h.vendorInstalled = fn }

// SetSessionClaim wires the turn slot of a session: a runtime switch holds it from its check until the new runtime is started, and a refused claim means a turn or a queued message is waiting; nil skips the claim.
func (h *Handler) SetSessionClaim(fn func(name string) (release func(), ok bool)) {
	h.sessionClaim = fn
}

// SetSessionStart wires the start guard of a session: a start the operator asks for holds it while the session comes up, and a refused guard means an account change or a runtime switch holds the session; nil skips the guard.
func (h *Handler) SetSessionStart(fn func(name string) (release func(), ok bool)) {
	h.sessionStart = fn
}

// SetModelOwner wires the lookup that names the vendor serving a model of any installed vendor.
func (h *Handler) SetModelOwner(fn func(modelID string) (string, error)) { h.modelOwner = fn }

// SetConnectionValidator wires the check that a connection exists, belongs to the vendor and is an API key.
func (h *Handler) SetConnectionValidator(fn func(ctx context.Context, vendor, connID string) error) {
	h.validateConnection = fn
}

// SetEffortValidator wires the check of `--effort` on session create against the efforts the resolved model offers.
func (h *Handler) SetEffortValidator(fn func(cmd, modelID, effort string) error) {
	h.validateEffort = fn
}

// SetGateResolver wires the per-vendor approval granularity, read by the host
// from the compiled backends' manifests. Until it is set, every vendor reports
// that it enforces nothing, which is the only truthful answer a daemon with
// nothing to ask can give.
func (h *Handler) SetGateResolver(fn func(vendor string) (grain, why string)) { h.gate = fn }

// SetRemoteBackend records whether the backend runs on a remote host, which
// refuses accounts at session creation.
func (h *Handler) SetRemoteBackend(remote bool) { h.remoteBackend = remote }

// ErrAccountVendor is returned when an account is requested for a session whose
// backend vendor cannot be determined, so the account cannot be checked.
var ErrAccountVendor = localized.CauseError("no backend vendor is known for this session: pass --vendor, or set HERRSCHER_BACKEND")

// ErrAccountConnection is returned when a session names both an account and a connection, which would
// leave the connection unused by the account the session spends on.
var ErrAccountConnection = localized.CauseError("a session takes either an account (a subscription) or a connection (an API key), not both; drop one of them")

// ErrAccountRemote is returned when an account is requested while the backend runs
// on a remote host, which resolves accounts in its own store.
var ErrAccountRemote = localized.CauseError("an account cannot be used while the backend runs on a remote host, which resolves accounts in its own store; unset HERRSCHER_REMOTE=backend to use accounts on this daemon, or drop the account")

// ErrConnectionUnverified is returned when a session names a connection the daemon cannot check.
var ErrConnectionUnverified = localized.CauseError("the daemon has no way to check this connection, so the session cannot use it")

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

func (h *Handler) checkModel(vendor, modelID string) error {
	if modelID == "" || h.validateModel == nil {
		return nil
	}
	return h.validateModel(vendor, modelID)
}

func (h *Handler) checkEffort(cmd, modelID, effort string) error {
	if effort == "" || h.validateEffort == nil {
		return nil
	}
	return h.validateEffort(cmd, modelID, effort)
}

func (h *Handler) checkAccount(runtime runtimeChoice, profile string) error {
	if profile == "" || h.validateAccount == nil {
		return nil
	}
	vendor, err := h.launchVendor(runtime)
	if err != nil {
		return h.causedBy(clitext.HostErrAccountResolve, clitext.Params{clitext.ParamAccount: profile}, err, ErrAccountVendor)
	}
	if vendor == "" {
		return h.failure(clitext.HostErrAccountResolve, clitext.Params{clitext.ParamAccount: profile}, ErrAccountVendor)
	}
	return h.validateAccount(vendor, profile)
}

func (h *Handler) checkAccountUsable(ctx context.Context, hostName string, runtime runtimeChoice, account string) error {
	if account == "" {
		return nil
	}
	if h.remoteBackend {
		return h.failure(clitext.HostErrAccountRemote, clitext.Params{clitext.ParamAccount: account}, ErrAccountRemote)
	}
	if hostName == "" {
		return h.checkAccount(runtime, account)
	}
	return h.checkAccountOnHost(ctx, hostName, runtime, account)
}

func (h *Handler) checkAccountOnHost(ctx context.Context, hostName string, runtime runtimeChoice, account string) error {
	if h.hs == nil {
		return h.failure(clitext.HostErrAccountCheckUnavailable, clitext.Params{clitext.ParamAccount: account, clitext.ParamHost: hostName}, ErrNoHostRegistered)
	}
	vendor, err := h.launchVendor(runtime)
	if err != nil {
		return h.causedBy(clitext.HostErrAccountResolve, clitext.Params{clitext.ParamAccount: account}, err, ErrAccountVendor)
	}
	if vendor == "" {
		return h.failure(clitext.HostErrAccountResolve, clitext.Params{clitext.ParamAccount: account}, ErrAccountVendor)
	}
	checkCtx, cancel := context.WithTimeout(ctx, h.accountCheckBound)
	defer cancel()
	if err := h.hs.CheckAccount(checkCtx, hostName, vendor, account); err != nil {
		return h.causedBy(clitext.HostErrAccountOnHost, clitext.Params{clitext.ParamAccount: account, clitext.ParamHost: hostName}, err)
	}
	return nil
}

func (h *Handler) launchVendor(runtime runtimeChoice) (string, error) {
	desired := h.vendorOf(runtime)
	if h.resolveVendor == nil {
		return desired, nil
	}
	return h.resolveVendor(desired, runtime.model, runtime.cmd)
}

// CoordView mirrors host.CoordinationView so the manager stays decoupled from
// the host package (no import cycle). The host wires an adapter implementing
// coordinationReader.
type CoordView struct {
	Role     string
	Lead     string
	Reported int
	Expected int
	Complete bool
}

type coordinationReader interface {
	CoordinationView(name string) (CoordView, bool)
}

type turnReader interface {
	TurnStartedAt(name string) (time.Time, bool)
	ResumeParkedTurn(name string)
}

// NewHandler builds a Handler. defaultCmd is the bridge command used when a
// session is created without an explicit cmd. partDir is the directory under
// which per-session participant journals live (participants/<name>.log). agents
// owns the durable agent homes used to provision sessions.
func NewHandler(messages *clitext.Messages, d channelAdmin, sup supervisor, wt Worktrees, fg forges, up updater, agents agentStore, st *state.State, defaultCmd, partDir string, defaultGateways []string, validateAccount func(vendor, profile string) error, resolveVendor func(vendor, modelID, cmd string) (string, error)) *Handler {
	handler := &Handler{log: obs.NewLogger(os.Stderr, slog.LevelInfo), messages: messages, lang: i18n.English, d: d, sup: sup, wt: wt, fg: fg, up: up, agents: agents, st: st, mcpKeeper: mcpregistry.NewKeeper(vault.DefaultDir()), mcpSource: mcpregistry.Source, defaultCmd: defaultCmd, partDir: partDir, defaultGateways: defaultGateways, validateAccount: validateAccount, resolveVendor: resolveVendor}
	handler.folds = transcripts.NewCache(handler.log)
	handler.accountCheckBound = AccountCheckTimeout
	return handler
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

// SetBotTokens wires the source that tells whether an agent has its own bot
// token on a gateway. Without it no agent is reported as having one.
func (h *Handler) SetBotTokens(tokens botTokens) { h.botTokens = tokens }

// SetKnownHost wires the check that a host name is registered on this daemon.
func (h *Handler) SetKnownHost(known func(name string) bool) { h.knownHost = known }

// SetProjectChanges wires the announcement of a session that changes its project, to its gateways and to the events socket.
func (h *Handler) SetProjectChanges(changes projectChanges) { h.projects = changes }

// SetForges gives the handler the forge connections that serve the forge commands.
func (h *Handler) SetForges(fg forges) { h.fg = fg }

// Transcripts returns the transcript reader shared by every session view and the budget gate of this handler.
func (h *Handler) Transcripts() *transcripts.Cache { return h.folds }

// PartDir returns the participants journal directory (used by tests/wiring).
func (h *Handler) PartDir() string { return h.partDir }

// SetCoordinationReader wires the join-state source used to enrich session list.
// nil-safe: until set, session list omits the coordination field.
func (h *Handler) SetCoordinationReader(r coordinationReader) { h.coord = r }

// SetTurnReader wires the running turn start and the parked-turn resume.
func (h *Handler) SetTurnReader(r turnReader) { h.turns = r }

// SetSeeder wires the live-session seed injector (host.Seed). The daemon calls
// this; the operator CLI leaves it nil (switch --handoff none still works).
func (h *Handler) SetSeeder(fn func(name, task string) bool) { h.seed = fn }

// SetSeedRefusal wires the announcement of a seed that no attempt delivered, called once after the last attempt.
func (h *Handler) SetSeedRefusal(fn func(name, task string)) { h.refuseSeed = fn }
