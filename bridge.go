package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"strconv"
	"strings"

	"github.com/Herrscherd/herrscher-contracts/backend"
	"github.com/Herrscherd/herrscher-contracts/memory"
	"github.com/Herrscherd/herrscher-contracts/plugin"
	"github.com/Herrscherd/herrscher/core/agentlaunch"
	"github.com/Herrscherd/herrscher/core/agenttools"
	"github.com/Herrscherd/herrscher/core/bridge"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/errortext"
	"github.com/Herrscherd/herrscher/core/host"
	"github.com/Herrscherd/herrscher/core/keyproxy"
	"github.com/Herrscherd/herrscher/core/memorylink"
	"github.com/Herrscherd/herrscher/core/modelcatalog"
	"github.com/Herrscherd/herrscher/core/scope"
	"github.com/Herrscherd/herrscher/core/skills"
	"github.com/Herrscherd/herrscher/core/startupsecret"
	"github.com/Herrscherd/herrscher/core/statedir"
)

func agentSwitches(messages *clitext.Messages, log *slog.Logger, rosterRoot, name string) (bool, bool) {
	lang := clitext.ClientLanguage()
	switches := []agentlaunch.Switch{
		agentlaunch.ContextDelta(messages, lang, rosterRoot, name, os.Getenv(agentlaunch.EnvContextDelta)),
		agentlaunch.StablePrefix(messages, lang, rosterRoot, name, os.Getenv(agentlaunch.EnvStablePrefix)),
	}
	for _, setting := range switches {
		if setting.Warning != "" {
			log.Warn("agent switch read as off", "notice", setting.Warning)
		}
	}
	return switches[0].On, switches[1].On
}

func runBridge(ctx context.Context, messages *clitext.Messages, args []string) error {
	translator := messages.For(clitext.ClientLanguage())
	flags := flag.NewFlagSet("bridge", flag.ContinueOnError)
	channel := channelFlag(messages, flags)
	backendFlags := declareBackendFlags(flags, translator)
	session := flags.String("session", "", translator.Text(clitext.BridgeFlagSession, nil))
	project := flags.String("project", "", translator.Text(clitext.BridgeFlagProject, nil))
	agent := flags.String("agent", "", translator.Text(clitext.BridgeFlagAgent, nil))
	projectPinned := flags.Bool("project-pinned", false, translator.Text(clitext.BridgeFlagProjectPinned, nil))
	verbose := flags.Bool("v", false, translator.Text(clitext.BridgeFlagVerbose, nil))
	hubSocket := flags.String("hub-socket", "", translator.Text(clitext.BridgeFlagHubSocket, nil))
	agentsRoot := flags.String("agents-root", "", translator.Text(clitext.BridgeFlagAgentsRoot, nil))
	extractor := flags.String("extractor", "", translator.Text(clitext.BridgeFlagExtractor, nil))
	journal := flags.String("journal", "", translator.Text(clitext.BridgeFlagJournal, nil))
	consolidateEvery := flags.Int("consolidate-every", 0, translator.Text(clitext.BridgeFlagConsolidateEvery, nil))
	statePath := flags.String("state", "", translator.Text(clitext.BridgeFlagState, nil))
	envStdin := flags.Bool("env-stdin", false, translator.Text(clitext.BridgeFlagEnvStdin, nil))
	if err := translator.Err(); err != nil {
		return err
	}
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}

	if *envStdin {
		stdin := bufio.NewReader(os.Stdin)
		if err := applyEnvFromStdin(messages, stdin); err != nil {
			return err
		}
		ctx = endWhenStdinCloses(ctx, stdin)
	}

	cfg, err := host.LoadConfig(messages, config.DefaultPath())
	if err != nil {
		return errortext.Localize(messages, clitext.ClientLanguage(), err)
	}

	startupsecret.Gateway.Capture()
	startupsecret.AnnounceKey.Capture()

	log := host.Logger(*verbose).With("component", "bridge", "session", *session)

	resolver, err := newResolver(messages, log, startupsecret.AnnounceKey.Value(startupsecret.AnnounceKeyVar))
	if err != nil {
		return errortext.Localize(messages, clitext.ClientLanguage(), err)
	}
	keys, err := keyproxy.Open(ctx, cfg.Keys, keyproxy.OSLoader(), log, nil)
	if err != nil && !errors.Is(err, keyproxy.ErrDisabled) {
		return err
	}
	defer host.CloseKeyProxy(ctx, log, keys)
	requestFor := bridgeRequests(log, messages, backendFlags, *statePath, *session)
	newBackend := func(_ string) (backend.Backend, error) {
		req := requestFor()
		req.Keys = keys
		engine, buildErr := agentlaunch.Build(ctx, messages, req)
		return engine, errortext.Localize(messages, clitext.ClientLanguage(), buildErr)
	}

	mem := buildMemory(ctx, resolver, log)
	if mem != nil {
		defer closeLogged(log, "memory", mem)
		provisionScope(ctx, mem, *project, *agent, log)
	}
	work := scope.Work{
		Session: *session, Project: *project, ProjectExplicit: projectGoverned(*statePath, *project, log), Agent: *agent,
		Extractor: *extractor, Journal: *journal, ConsolidateEvery: *consolidateEvery,
	}
	orch := buildOrchestrator(ctx, mem, work, learnedSkillsDefault(*statePath, log), log)
	if orch != nil {
		defer closeLogged(log, "orchestrator", orch)
	}
	rosterRoot := agentsRootOrDefault(*agentsRoot)
	contextDelta, stablePrefix := agentSwitches(messages, log, rosterRoot, *agent)
	workDir, err := os.Getwd()
	if err != nil {
		return err
	}
	opts := bridge.Options{
		Channel:          *channel,
		Log:              log,
		HubSocket:        *hubSocket,
		Roster:           agentlaunch.NewRoster(messages, rosterRoot),
		Capabilities:     os.Getenv(agentlaunch.EnvCapabilities),
		SelfToolsBytes:   selfToolsBytes(),
		ContextDelta:     contextDelta,
		StablePrefix:     stablePrefix,
		LaunchProject:    *project,
		ProjectPinned:    *projectPinned,
		MemoryAgent:      *agent,
		OutboundMaxBytes: cfg.EffectiveOutboundMaxBytes(),
		ApprovalWait:     agenttools.BridgeApprovalWait(),
		Budgets:          agentlaunch.Budgets(rosterRoot, *agent, agentlaunch.RecallSettings(*statePath)),
		Skills:           agentlaunch.Skills(ctx, *statePath, workDir, *session),
		MCPCalls:         agentlaunch.MCPCalls(*statePath, *session),
	}
	opts.CanPin = func(project string) bool { return sessionMayPin(*statePath, *session, project, log) }
	opts.Governed = func(project string) bool { return projectGoverned(*statePath, project, log) }
	if mem != nil {
		opts.Scope = vaultScopeResolver{mem: mem, log: log}
	}
	return runBridgeWithOutbox(ctx, newBackend, orch, opts, *statePath)
}

func agentsRootOrDefault(root string) string {
	if root != "" {
		return root
	}
	return statedir.DefaultAgents()
}

type backendFlags struct {
	cmd     *string
	kind    *string
	vendor  *string
	resume  *string
	modelID *string
	account *string
}

func declareBackendFlags(flags *flag.FlagSet, translator *clitext.Translator) backendFlags {
	parsed := backendFlags{
		cmd:     flags.String("cmd", "", translator.Text(clitext.BridgeFlagCmd, nil)),
		kind:    flags.String("backend", "", translator.Text(clitext.BridgeFlagBackend, nil)),
		vendor:  flags.String("vendor", "", translator.Text(clitext.BridgeFlagVendor, nil)),
		resume:  flags.String("resume", "", translator.Text(clitext.BridgeFlagResume, nil)),
		modelID: flags.String("model", "", translator.Text(clitext.BridgeFlagModel, nil)),
		account: flags.String("account", "", translator.Text(clitext.BridgeFlagAccount, nil)),
	}
	flags.Bool("stream", true, translator.Text(clitext.BridgeFlagStream, nil))
	return parsed
}

func (f backendFlags) request(models *modelcatalog.Discovery, skillRoot, libraryRoot string) agentlaunch.Request {
	return agentlaunch.Request{
		Vendor: *f.vendor, Cmd: *f.cmd, Kind: *f.kind, Resume: *f.resume, ModelID: *f.modelID, Account: *f.account,
		Models: models, SkillRoot: skillRoot, LibraryRoot: libraryRoot,
	}
}

func workingSkillRoot() string {
	cwd, err := os.Getwd()
	if err != nil || skills.LinkedLearnedDir(cwd) != "" {
		return ""
	}
	return skills.LearnedHome(cwd)
}

func runBridgeWithOutbox(ctx context.Context, newBackend bridge.BackendFactory, orch memory.Orchestrator, opts bridge.Options, statePath string) error {
	root, err := statedir.Outboxes(statePath)
	if err != nil {
		return fmt.Errorf("outbox root: %w", err)
	}
	opts.OutboxRoot = root
	return bridge.Run(ctx, newBackend, orch, opts)
}

func bridgeRequests(log *slog.Logger, messages *clitext.Messages, flags backendFlags, statePath, session string) func() agentlaunch.Request {
	models := agentlaunch.ModelDiscoveryAt(messages, statePath)
	skillRoot := workingSkillRoot()
	return func() agentlaunch.Request {
		return flags.request(models, skillRoot, agentlaunch.LibraryRoot(log, statePath, session))
	}
}

func buildMemory(ctx context.Context, resolver *memorylink.Resolver, log *slog.Logger) memory.Memory {
	mem, _, err := resolver.Memory(ctx, plugin.Default.Memories(), os.Getenv)
	if err != nil {
		log.Debug("memory disabled", "err", err)
		return nil
	}
	return mem
}

func provisionScope(ctx context.Context, mem memory.Memory, project, agent string, log *slog.Logger) {
	provisioner, ok := mem.(memory.Provisioner)
	if !ok {
		return
	}
	if project != "" {
		if err := provisioner.EnsureProject(ctx, memory.ProjectKey(project), project); err != nil {
			log.Warn("ensure project root", "project", project, "err", err)
		}
	}
	if agent != "" {
		if err := provisioner.EnsureAgent(ctx, memory.AgentKey(agent), agent); err != nil {
			log.Warn("ensure agent root", "agent", agent, "err", err)
		}
	}
}

type vaultScopeResolver struct {
	mem memory.Memory
	log *slog.Logger
}

func (r vaultScopeResolver) Resolve(ctx context.Context, prompt string) string {
	nodes, err := r.mem.Search(ctx, memory.Query{Kinds: []memory.NodeKind{memory.KindProject}})
	if err != nil {
		r.log.Warn("list known projects", "err", err)
		return ""
	}
	known := make([]string, 0, len(nodes))
	for _, n := range nodes {
		known = append(known, strings.TrimPrefix(n.Key, "projects/"))
	}
	chosen := scope.MatchProject(prompt, known)
	if chosen == "" {
		return ""
	}
	if p, ok := r.mem.(memory.Provisioner); ok {
		if err := p.EnsureProject(ctx, memory.ProjectKey(chosen), chosen); err != nil {
			r.log.Warn("ensure project root", "project", chosen, "err", err)
		}
	}
	return chosen
}

func learnedSkillsDefault(statePath string, log *slog.Logger) scope.LearnedSkills {
	chosen, err := agentlaunch.LearnedSkillsDefault(statePath)
	if err != nil {
		log.Debug("learned-skills default unreadable, keeping the plugin default", "err", err)
	}
	return chosen
}

func projectGoverned(statePath, project string, log *slog.Logger) bool {
	governed, err := agentlaunch.ProjectGoverned(statePath, project)
	if err != nil {
		log.Debug("project governance unreadable, treating the project as governed", "err", err)
		return true
	}
	return governed
}

func sessionMayPin(statePath, session, project string, log *slog.Logger) bool {
	allowed, err := agentlaunch.SessionMayPin(statePath, session, project)
	if err != nil {
		log.Debug("session rights unreadable, keeping the launch scope", "err", err)
	}
	return allowed
}

func buildOrchestrator(ctx context.Context, mem memory.Memory, work scope.Work, learnedSkills scope.LearnedSkills, log *slog.Logger) memory.Orchestrator {
	disabled := func(kind string, err error) memory.Orchestrator {
		log.Debug("orchestrator disabled", "kind", kind, "err", err)
		return nil
	}
	orchestrators := plugin.Default.Orchestrators()
	for i := range orchestrators {
		declared := &orchestrators[i]
		if declared.Orchestrator == nil {
			continue
		}
		cfg, err := plugin.Resolve(declared.Manifest.Config, os.Getenv)
		if err != nil {
			return disabled(declared.Manifest.Kind, err)
		}
		work.Configure(&cfg)
		learnedSkills.Configure(&cfg)
		orch, err := agentlaunch.NewLocalOrchestrator(ctx, log, *declared, cfg, mem)
		if err != nil {
			return disabled(declared.Manifest.Kind, err)
		}
		return orch
	}
	return nil
}

func endWhenStdinCloses(ctx context.Context, stdin io.Reader) context.Context {
	ctx, cancel := context.WithCancel(ctx)
	go func() {
		defer cancel()
		if _, err := io.Copy(io.Discard, stdin); err != nil {
			slog.Debug("stdin read ended with an error", "err", err)
		}
	}()
	return ctx
}

func applyEnvFromStdin(messages *clitext.Messages, r io.Reader) error {
	reader := bufio.NewReader(r)
	var block strings.Builder
	for {
		line, err := reader.ReadString('\n')
		trimmed := strings.TrimRight(line, "\r\n")
		if trimmed != "" {
			block.WriteString(trimmed)
			_ = block.WriteByte('\n')
		} else if line != "" {
			break
		}
		if err != nil {
			break
		}
	}
	for key, v := range backend.ParseEnvSetting(block.String()) {
		if err := os.Setenv(key, v); err != nil {
			return renderCaused(messages, clitext.ClientLanguage(), err, clitext.BridgeEnvStdinFailed, clitext.Params{clitext.ParamKey: key})
		}
	}
	return nil
}

func closeLogged(log *slog.Logger, what string, c io.Closer) {
	if err := c.Close(); err != nil {
		log.Warn("close failed", "what", what, "err", err)
	}
}

func selfToolsBytes() int {
	size, err := strconv.Atoi(os.Getenv(agenttools.EnvSelfToolsBytes))
	if err != nil || size < 0 {
		return 0
	}
	return size
}
