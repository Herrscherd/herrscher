package manager

import (
	"context"
	"errors"
	"strconv"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/accountlist"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/fleet"
	"github.com/Herrscherd/herrscher/core/internal/gitref"
	"github.com/Herrscherd/herrscher/core/internal/slug"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

type createRequest struct {
	name, base, branch string
	home               state.HomeRef
	admin              channelAdmin
	adopted            string
	runtime            runtimeChoice
	options            sessionOptions
	hostName           string
	account            string
	connection         string
	repo               string
	notice             *contracts.Notice
	outage             *contracts.Notice
	mode               string
	shared             bool
	lang               string
}

func (h *Handler) sessionCreateRun(ctx context.Context, input contracts.Input) (contracts.Result, error) {
	actor, actorErr := h.actorOfCaller(ctx)
	if actorErr != nil {
		return contracts.Result{}, actorErr
	}
	if writerErr := h.checkProjectWriter(ctx, input); writerErr != nil {
		return contracts.Result{}, writerErr
	}
	req, err := h.parseCreateRequest(ctx, input)
	if err != nil {
		return contracts.Result{}, err
	}
	project, _ := input.Lookup("project")
	placeSlot, readyErr := h.checkHostReadyForSession(ctx, req.hostName, req.name, project)
	if readyErr != nil {
		return contracts.Result{}, readyErr
	}
	defer placeSlot.Release()
	place, err := h.placeSession(ctx, input, &req)
	if err != nil {
		return contracts.Result{}, err
	}
	defer place.space.claim.Release()
	approvalsNote := h.approvalsNote(req, place.space)
	runDir := place.space.path
	if runDir == "" {
		runDir = place.repo
	}
	sess := newSessionRecord(req, place.space, place.project, place.repoName, runDir)
	sess.Guest = actor.Guest
	sess.Person = actor.SessionOwner()
	slot, err := h.openChannel(ctx, req, h.st.QualifiedName(req.name))
	if err != nil {
		if _, unsupported := errors.AsType[*UnsupportedHomeTypeError](err); unsupported {
			return contracts.Result{}, err
		}
		return contracts.Result{}, errors.Join(err, h.rollbackPlacement(ctx, place, req.name))
	}
	sess.ChannelID, sess.Owned, sess.Type = slot.id, slot.owned, slot.typ
	sess.GatewayOpenedAt = h.channelOpenedAt(sess, slot)
	sess.Approvals = req.mode
	if err := h.persisted(func() error { return h.st.AddSessionInSlot(sess, placeSlot) }); err != nil {
		rollbackErr := h.rollbackPlacement(ctx, place, req.name)
		if note := h.tidyChannel(ctx, sess); note != "" {
			h.log.Warn("channel rollback", "session", req.name, "note", note)
		}
		return contracts.Result{}, errors.Join(h.causedBy(clitext.HostErrPersist, clitext.Params{}, err), rollbackErr)
	}
	h.warnIfFailed(h.sup.StartWithin(sess, supervisorGrace), "start "+req.name)
	notices := sessionCreateNotices(place, req)
	h.sendSessionBanner(ctx, req, sess.ChannelID, notices)
	h.announceAccount(ctx, req, sess.ChannelID)
	lang := h.noticeLanguage(req.lang)
	banner := h.renderNotices(lang, notices)
	if place.home {
		banner = h.homeBanner(lang, banner)
	}
	if req.hostName != "" {
		banner = h.hostBanner(lang, req, banner)
	}
	return contracts.DataResult(h.text(clitext.SessionRunning, clitext.Params{clitext.ParamChannel: channelRef(req.admin, sess.ChannelID), clitext.ParamBanner: banner, clitext.ParamApprovals: approvalsNote})), nil
}

func (h *Handler) homeBanner(lang i18n.Language, rest string) string {
	return bannerAbove(h.messages.For(lang).Text(clitext.SessionNoProjectBanner, nil), rest)
}

func (h *Handler) hostBanner(lang i18n.Language, req createRequest, rest string) string {
	text := h.messages.For(lang)
	return bannerAbove(text.Text(clitext.SessionHostBanner, clitext.Params{
		clitext.ParamHost:    req.hostName,
		clitext.ParamAccount: accountlist.Label(text, req.account),
	}), rest)
}

func bannerAbove(line, rest string) string {
	if rest == "" {
		return line
	}
	return line + "\n" + rest
}

func (h *Handler) sendSessionBanner(ctx context.Context, req createRequest, channelID string, notices []contracts.Notice) {
	if req.admin == nil {
		h.log.Warn("session banner not sent, no running gateway owns its conversation", "session", req.name, "gateways", req.options.gateways)
		return
	}
	for _, notice := range notices {
		h.notifyChannel(ctx, "", req, channelID, notice)
	}
}

func sessionCreateNotices(place placement, req createRequest) []contracts.Notice {
	var notices []contracts.Notice
	if !place.home {
		notices = append(notices, sessionBannerNotice(place.repo, req.name, place.space.path, req.branchName(place.wt), req.runtime.cmd, req.runtime.model, req.shared))
	}
	if notice, ok := mcpProfileNotice(place.mcp); ok {
		notices = append(notices, notice)
	}
	if notice, ok := baseIgnoredNotice(req.base, place.space.base, req.shared); ok {
		notices = append(notices, notice)
	}
	return notices
}

func (h *Handler) actorOfCaller(ctx context.Context) (authz.Actor, error) {
	return h.st.ActorOfPrincipal(contracts.PrincipalFrom(ctx))
}

func (h *Handler) resolveCreateHost(input contracts.Input, agentName string) (string, error) {
	requested, err := h.projectHostFor(input, h.requestedHost(input, agentName))
	if err != nil {
		return "", err
	}
	hostName := normalizeHost(requested)
	if err := h.checkHostProject(hostName, input); err != nil {
		return "", err
	}
	return hostName, nil
}

func (h *Handler) checkHostProject(hostName string, input contracts.Input) error {
	project, _ := input.Lookup("project")
	return h.checkProjectOn(hostName, project)
}

func (h *Handler) checkProjectOn(hostName, project string) error {
	if hostName == "" {
		_, err := h.st.ProjectHostFor(project, fleet.Local)
		return h.projectFault(project, err)
	}
	if h.hs == nil {
		return nil
	}
	return h.hs.CheckProject(hostName, project)
}

type createChoices struct {
	mode, base, branch, lang string
}

func (req createRequest) branchName(worktrees Worktrees) string {
	if req.branch != "" {
		return req.branch
	}
	return worktrees.Branch(req.name)
}

func (h *Handler) parseCreateName(input contracts.Input) (string, error) {
	raw, ok := input.Lookup(nameParam)
	if !ok {
		return "", h.failure(clitext.HostErrMissingName, nil, ErrMissingName)
	}
	name := slug.Of(raw)
	if name == "" || !sessionNameRe.MatchString(name) {
		return "", &cli.InvalidValueError{Field: nameParam, Value: raw, Hint: "use letters, digits, - or _ (max 64, no /, spaces or ..)"}
	}
	if _, exists := h.st.FindSession(name); exists {
		return "", &SessionExistsError{Name: name}
	}
	if n := len(h.st.SnapshotSessions()); n >= maxSessions {
		return "", NewSessionLimitError(h.messages, maxSessions)
	}
	return name, nil
}

func (h *Handler) parseCreateChoices(input contracts.Input) (createChoices, error) {
	mode := strings.TrimSpace(input.Get("approvals"))
	if mode == "" {
		mode = h.defaultApprovalMode()
	}
	if modeErr := validateApprovalsMode(mode); modeErr != nil {
		return createChoices{}, modeErr
	}
	base, _ := input.Lookup("base")
	if baseErr := h.checkCreateBase(base); baseErr != nil {
		return createChoices{}, baseErr
	}
	branch, _ := input.Lookup("branch")
	if branchErr := h.checkCreateBranch(branch); branchErr != nil {
		return createChoices{}, branchErr
	}
	lang, err := parseSessionLanguage(input)
	if err != nil {
		return createChoices{}, err
	}
	return createChoices{mode: mode, base: base, branch: branch, lang: lang}, nil
}

func (h *Handler) settleCreateAccount(ctx context.Context, runtime runtimeChoice, hostName, planned, explicitAccount string) (runtimeChoice, string, *contracts.Notice, *contracts.Notice) {
	chosenAccount := explicitAccount != "" || h.agentAccount(runtime.agent) != "" || h.agentFallbackOff(runtime.agent)
	account, accountNotice := h.balanceAccount(ctx, runtime, hostName, planned, chosenAccount)
	local := hostName == "" && !h.remoteBackend
	runtime, outageNotice := h.fallbackModelWhenUnavailable(runtime, accountNotice, local)
	return runtime, account, accountNotice, outageNotice
}

func (h *Handler) parseCreateRequest(ctx context.Context, input contracts.Input) (createRequest, error) {
	name, err := h.parseCreateName(input)
	if err != nil {
		return createRequest{}, err
	}
	terminalOnly := input.Bool("terminal-only")
	adopted, _ := input.Lookup("channel-id")
	home, admin, err := h.chooseHome(ctx, input, adopted, terminalOnly)
	if err != nil {
		return createRequest{}, err
	}
	runtime, err := h.chooseRuntime(input)
	if err != nil {
		return createRequest{}, err
	}
	options, err := h.parseSessionOptions(input, home, adopted)
	if err != nil {
		return createRequest{}, err
	}
	options.caps = h.withAgentCostCap(runtime.agent, options.caps)
	admin = h.announcingAdmin(adopted, options.gateways, admin)
	explicitAccount, _ := input.Lookup("account")
	hostName, planned, err := h.checkSessionAccount(ctx, input, runtime)
	if err != nil {
		return createRequest{}, err
	}
	if cycleErr := checkParentCycle(name, options.parent, h.st.SnapshotSessions()); cycleErr != nil {
		return createRequest{}, cycleErr
	}
	choices, err := h.parseCreateChoices(input)
	if err != nil {
		return createRequest{}, err
	}
	runtime, account, accountNotice, outageNotice := h.settleCreateAccount(ctx, runtime, hostName, planned, explicitAccount)
	connection, _ := input.Lookup("connection")
	if connErr := h.checkSessionConnection(ctx, runtime, account, connection); connErr != nil {
		return createRequest{}, connErr
	}
	repo, _ := input.Lookup(repoParam)
	shared := input.Bool("shared")
	if choices.branch != "" && shared {
		return createRequest{}, h.failure(clitext.SessionCreateBranchShared, clitext.Params{clitext.ParamBranch: strconv.Quote(choices.branch)}, ErrBranchShared)
	}
	return createRequest{
		connection: connection,
		repo:       repo,
		lang:       choices.lang,
		name:       name,
		base:       choices.base,
		branch:     choices.branch,
		home:       home,
		admin:      admin,
		adopted:    adopted,
		runtime:    runtime,
		options:    options,
		hostName:   hostName,
		account:    account,
		notice:     accountNotice,
		outage:     outageNotice,
		mode:       choices.mode,
		shared:     shared,
	}, nil
}

func (h *Handler) chooseHome(ctx context.Context, input contracts.Input, adopted string, terminalOnly bool) (state.HomeRef, channelAdmin, error) {
	home, admin := h.st.Home, h.d
	if terminalOnly {
		home = state.TerminalHome()
		admin = h.td
	}
	under, ok := input.Lookup("under")
	if !ok || under == "" {
		if terminalOnly && admin == nil {
			return state.HomeRef{}, nil, h.failure(clitext.HostErrNoChannelAdmin, nil, ErrNoChannelAdmin)
		}
		return home, admin, nil
	}
	if adopted != "" {
		return state.HomeRef{}, nil, h.failure(clitext.HostErrConflictingChannel, nil, ErrConflictingChannel)
	}
	if terminalOnly {
		return state.HomeRef{}, nil, h.failure(clitext.HostErrConflictingPlacement, nil, ErrConflictingPlacement)
	}
	if admin == nil {
		return state.HomeRef{}, nil, h.failure(clitext.HostErrNoChannelAdmin, nil, ErrNoChannelAdmin)
	}
	home, err := h.inspectHome(ctx, admin, under)
	if err != nil {
		return state.HomeRef{}, nil, err
	}
	return home, admin, nil
}

func (h *Handler) inspectHome(ctx context.Context, admin channelAdmin, under string) (state.HomeRef, error) {
	kind, err := admin.Kind(ctx, under)
	if err != nil {
		return state.HomeRef{}, h.causedBy(clitext.HostErrInspectChannel, clitext.Params{}, err)
	}
	if !state.KindOfHome(kind).CanBeHome() {
		return state.HomeRef{}, &ChannelKindError{Channel: under, Kind: kind}
	}
	return state.HomeRef{ID: under, Type: kind}, nil
}

func newSessionRecord(req createRequest, space workspace, project, repo, runDir string) state.Session {
	runtime, options := req.runtime, req.options
	return state.Session{
		Name: req.name, Cmd: runtime.cmd, Backend: runtime.backend, Vendor: runtime.vendor, ModelID: runtime.model,
		Worktree: space.path, Scratch: space.scratch, Dir: runDir, Base: space.base, Project: project, Repo: repo, Agent: runtime.agent,
		MemoryProject: options.memProject, MemoryAgent: options.memAgent, ProjectPinned: options.projectPinned,
		Parent: options.parent, Gateways: options.gateways, Extractor: options.extractor, Journal: options.journal,
		ConsolidateEvery: options.consolidateEvery, CostCap: options.caps.cost, TokenCap: options.caps.tokens,
		CohortCostCap: options.caps.cohortCost, CohortTokenCap: options.caps.cohortTokens, Host: req.hostName,
		Account: req.account, Connection: req.connection, Language: req.lang,
	}
}

func (h *Handler) checkCreateBranch(branch string) error {
	if branch == "" {
		return nil
	}
	if err := gitref.CheckBranch(branch); err != nil {
		return h.failure(clitext.WorktreeBranchInvalid, clitext.Params{clitext.ParamBranch: strconv.Quote(branch)}, err)
	}
	return nil
}

func (h *Handler) checkCreateBase(base string) error {
	if err := gitref.CheckBase(base); err != nil {
		return h.failure(clitext.WorktreeFlagBase, clitext.Params{clitext.ParamRef: strconv.Quote(base)}, err)
	}
	return nil
}

func baseIgnoredNotice(requested, applied string, shared bool) (contracts.Notice, bool) {
	if requested == "" || requested == applied {
		return contracts.Notice{}, false
	}
	code := contracts.CodeSessionBaseIgnored
	if shared {
		code = contracts.CodeSessionBaseIgnoredShared
	}
	return contracts.Notice{Code: code, Args: []contracts.Arg{contracts.Text(refParam, strconv.Quote(requested))}}, true
}

func baseIgnoredKey(shared bool) clitext.Key {
	if shared {
		return clitext.SessionCreateBaseIgnoredShared
	}
	return clitext.SessionCreateBaseIgnored
}
