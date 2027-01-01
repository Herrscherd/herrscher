package host

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/gateway"
	"github.com/Herrscherd/herrscher/core/connectors"
	"github.com/Herrscherd/herrscher/core/internal/agent/botdoor"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/approval/approvalview"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/connection"
	"github.com/Herrscherd/herrscher/core/internal/daemonsocket"
	"github.com/Herrscherd/herrscher/core/internal/forge"
	"github.com/Herrscherd/herrscher/core/internal/session/lifecycle"
	"github.com/Herrscherd/herrscher/core/internal/session/live"
	"github.com/Herrscherd/herrscher/core/internal/session/presence"
	"github.com/Herrscherd/herrscher/core/service"
)

const defaultTeardownGrace = service.StopTeardownGrace

func (h *hub) operatorCommands() asOperator {
	return asOperator{disp: h, lang: h.languages.operator, messages: h.messages}
}

func (h *hub) sessionCommands(name string) asSession {
	return asSession{disp: h, session: name, lang: h.languages.session(name), messages: h.messages}
}

func (h *hub) sessionServer(name string) daemonsocket.Server {
	return daemonsocket.Server{Commands: h.sessionCommands(name), CancelOnHangUp: true, JoinBudget: presence.LateShare(h.teardownGrace), OnOverrun: h.presence.WarnCommandOverrun}
}

func (h *hub) WantsJSON(args []string) bool {
	return h.reg.WantsJSON(args)
}

func (h *hub) Dispatch(ctx context.Context, args []string) (contracts.Result, error) {
	route, routed, err := h.mentions.routeOf(ctx, args)
	if err != nil {
		return contracts.Result{}, h.door.refusedDispatch(ctx, args, err)
	}
	if !routed {
		return h.dispatchArgs(ctx, args)
	}
	if _, err := h.dispatchArgs(ctx, route.args); err != nil {
		return contracts.Result{}, err
	}
	return h.mentions.ack(ctx, route.child), nil
}

func (h *hub) dispatchArgs(ctx context.Context, args []string) (contracts.Result, error) {
	admitted, err := h.door.authorize(ctx, args)
	if err != nil {
		return contracts.Result{}, h.door.refusedDispatch(ctx, args, err)
	}
	res, runErr := h.dispatchAuthorized(authz.WithHolder(ctx, admitted.Holder), args)
	if admitted.Session != "" {
		h.door.announceSelfRun(admitted, runErr)
	}
	return res, h.door.refusedTakenName(ctx, runErr)
}

func (h *hub) dispatchAuthorized(ctx context.Context, args []string) (contracts.Result, error) {
	ctx = lifecycle.WithCloseGuard(ctx, h.presence)

	if !h.reconciles(args) {
		return h.dispatchBounded(ctx, args)
	}

	return h.reconciling(ctx, h.reg.DeclaredBound(args), func(runCtx context.Context) (contracts.Result, error) {
		return h.reg.Dispatch(runCtx, args)
	})
}

func (h *hub) dispatchBounded(ctx context.Context, args []string) (contracts.Result, error) {
	runCtx, cancel := withDeclaredBound(ctx, h.reg.DeclaredBound(args))
	defer cancel()
	return h.reg.Dispatch(runCtx, args)
}

func (h *hub) reconciles(args []string) bool {
	index := h.reg.Index()
	path, _, _ := index.Resolve(args)
	facts, mounted := index.Mounted(path)
	return !mounted || facts.Reconciled
}

func (h *hub) Create(ctx context.Context, spec gateway.CreateSession) (contracts.Result, error) {
	return h.create(ctx, spec, "", "")
}

func (h *hub) CreateCoordinated(ctx context.Context, spec gateway.CreateSession, vendor, model string) (contracts.Result, error) {
	return h.create(ctx, spec, vendor, model)
}

func (h *hub) create(ctx context.Context, spec gateway.CreateSession, vendor, model string) (contracts.Result, error) {
	guest, err := h.door.admitCreate(ctx, spec.Name)
	if err != nil {
		return contracts.Result{}, err
	}
	if guest {
		spec, vendor, model = guestSpec(spec), "", ""
	}
	readsOnly, err := h.bots.Creation(ctx, spec.Agent)
	if err != nil {
		return contracts.Result{}, err
	}
	args := createArgs(spec, vendor, model)
	if readsOnly {
		args[paramApprovals] = string(approval.ModePlan)
	}
	createPath := []string{nsSession, verbCreate}
	res, err := h.reconciling(ctx, h.reg.DeclaredBound(createPath), func(runCtx context.Context) (contracts.Result, error) {
		return h.reg.Run(runCtx, createPath, command.Input{Args: args})
	})
	return res, h.door.refusedTakenName(ctx, err)
}

func guestSpec(spec gateway.CreateSession) gateway.CreateSession {
	return gateway.CreateSession{
		Name:           spec.Name,
		ChannelID:      spec.ChannelID,
		Project:        spec.Project,
		Gateways:       spec.Gateways,
		Shared:         spec.Shared,
		Agent:          spec.Agent,
		ProjectPinned:  spec.ProjectPinned,
		CostCap:        spec.CostCap,
		TokenCap:       spec.TokenCap,
		CohortCostCap:  spec.CohortCostCap,
		CohortTokenCap: spec.CohortTokenCap,
	}
}

func createArgs(spec gateway.CreateSession, vendor, model string) map[string]string {
	args := map[string]string{paramName: spec.Name}
	setStr := func(key, value string) {
		if value != "" {
			args[key] = value
		}
	}
	setStr("channel-id", spec.ChannelID)
	setStr("project", spec.Project)
	setStr("repo", spec.Repo)
	setStr("clone", spec.Clone)
	setStr("cmd", spec.Cmd)
	setStr("backend", spec.Backend)
	setStr("vendor", vendor)
	if model == "" {
		model = spec.Model
	}
	setStr("model", model)
	setStr("host", spec.Host)
	setStr("account", spec.Account)
	setStr("effort", spec.Effort)
	setStr(paramAgent, spec.Agent)
	setStr("memory-project", spec.MemoryProject)
	setStr("memory-agent", spec.MemoryAgent)
	setStr("extractor", spec.Extractor)
	setStr("journal", spec.Journal)
	setStr("base", spec.Base)
	setStr("parent", spec.Parent)
	if len(spec.Gateways) > 0 {
		args["gateways"] = strings.Join(spec.Gateways, ",")
	}
	if spec.TerminalOnly {
		args["terminal-only"] = valueTrue
	}
	if spec.Shared {
		args["shared"] = valueTrue
	}
	if spec.ProjectPinned {
		args["project-pinned"] = valueTrue
	}
	if spec.ConsolidateEvery != 0 {
		args["consolidate-every"] = strconv.Itoa(spec.ConsolidateEvery)
	}
	return args
}

func (h *hub) Close(ctx context.Context, name string, force bool) (contracts.Result, error) {
	ctx = lifecycle.WithCloseGuard(ctx, h.presence)
	args := map[string]string{paramName: name}
	if force {
		args["force"] = valueTrue
	}
	closePath := []string{nsSession, verbClose}
	notifyKept := h.sessions.KeptTurnsAbandonment(name)
	result, err := h.reconciling(ctx, h.reg.DeclaredBound(closePath), func(runCtx context.Context) (contracts.Result, error) {
		return h.reg.Run(runCtx, closePath, command.Input{Args: args})
	})
	if err == nil {
		notifyKept(ctx)
	}
	return result, err
}

func (h *hub) Sessions() []contracts.SessionInfo {
	return h.infos.All(context.Background())
}

func (h *hub) Scrollback(name string) []gateway.ScrollbackLine {
	return h.infos.Scrollback(name)
}

func (h *hub) Resume(name string) error {
	return h.localized(h.presence.Resume(name))
}

func (h *hub) RestartWithResume(name, conversation string) error {
	return h.presence.RestartWithResume(name, conversation)
}

func (h *hub) Interrupt(name string) bool {
	return h.sessions.Interrupt(name)
}

func (h *hub) Submit(name string, inbound gateway.Inbound) bool {
	ctx, authored := asAuthor(context.Background(), inbound)
	if !authored {
		return false
	}
	reservation, err := h.bots.Admit(ctx, name, inbound.Conversation.Gateway)
	if err != nil {
		return false
	}
	return botdoor.GiveBack(reservation, h.sessions.Submit(context.WithoutCancel(ctx), name, inbound)) == nil
}

func (h *hub) Send(ctx context.Context, name string, inbound gateway.Inbound) error {
	reservation, err := h.bots.Admit(ctx, name, inbound.Conversation.Gateway)
	if err != nil {
		return err
	}
	if err := h.deliver(ctx, name, inbound); err != nil {
		return botdoor.GiveBack(reservation, err)
	}
	return nil
}

func (h *hub) deliver(ctx context.Context, name string, inbound gateway.Inbound) error {
	route, routed, err := h.mentions.route(ctx, name, inbound.Text, len(inbound.Attachments) > 0)
	if err != nil {
		return err
	}
	if routed {
		err = h.bots.Permits(ctx, route.Child, inbound.Conversation.Gateway)
		if err != nil {
			return err
		}
		inbound.Text = route.Text
		return h.sessions.SubmitRouted(ctx, name, route.Child, inbound)
	}
	if err := h.door.admitChat(ctx, name); err != nil {
		return err
	}
	if err := h.sessions.Submit(context.WithoutCancel(ctx), name, inbound); err != nil {
		if _, missing := errors.AsType[*live.NotRunningError](err); missing {
			return gateway.ErrNoSession
		}
		return err
	}
	return nil
}

func (h *hub) Pick(name, value string) bool {
	if connection.IsPick(value) {
		return false
	}
	handled, err := approvalview.AnswerPick(h.messages, h.approvals, name, value, true)
	if err != nil {
		slog.Debug("approval pick refused", "session", name, "err", err)
		return false
	}
	return handled || h.sessions.Pick(name, value)
}

func (h *hub) Repos(ctx context.Context) ([]gateway.RepoRef, error) {
	out := workspaceRepos(h.st.WorkspaceRoot())
	connections, err := h.forges.ForgeConnections(ctx)
	if err != nil {
		slog.Warn("repos unavailable", "err", err)
		return out, nil
	}
	for _, granted := range connections {
		repos, err := forge.New(granted.Credentials, granted.Host).List(ctx)
		if err != nil {
			slog.Warn("repos unavailable", "err", err)
			continue
		}
		out = append(out, remoteRepos(coveredRepos(granted.Folders, repos))...)
	}
	return out, nil
}

func coveredRepos(folders []string, repos []forge.Repo) []forge.Repo {
	covered := make(map[string]bool, len(folders))
	for _, folder := range folders {
		if canonical, err := connectors.CanonicalRepository(folder); err == nil {
			covered[canonical] = true
		}
	}
	var out []forge.Repo
	for _, repo := range repos {
		if canonical, err := connectors.CanonicalRepository(repo.FullName); err == nil && covered[canonical] {
			out = append(out, repo)
		}
	}
	return out
}

func remoteRepos(repos []forge.Repo) []gateway.RepoRef {
	out := make([]gateway.RepoRef, 0, len(repos))
	for _, repo := range repos {
		spec := repo.Spec()
		if spec == "" {
			continue
		}
		out = append(out, gateway.RepoRef{Name: spec, Description: repo.Desc})
	}
	return out
}

func workspaceRepos(workspace string) []gateway.RepoRef {
	if workspace == "" {
		return nil
	}
	entries, err := os.ReadDir(workspace)
	if err != nil {
		return nil
	}
	var out []gateway.RepoRef
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		if _, err := os.Stat(filepath.Join(workspace, entry.Name(), ".git")); err != nil {
			continue
		}
		out = append(out, gateway.RepoRef{Name: entry.Name(), Description: "workspace checkout", Local: true})
	}
	return out
}

var (
	_ gateway.SessionControl = (*hub)(nil)
	_ gateway.AgentDirectory = (*hub)(nil)
)

func (h *hub) AgentVoices(gatewayKind string) []gateway.AgentVoice {
	return h.voices.AgentVoices(gatewayKind)
}
