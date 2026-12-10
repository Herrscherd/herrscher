// Package backendfixture declares the backend fixture the core tests need, without importing any backend module.
package backendfixture

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/config"
)

const (
	// Kind is the backend kind of the fixture.
	Kind = "testbackend"
	// TokenEnv is the variable the fixture reads its OAuth token from.
	TokenEnv = envOAuthVar
	// GatewayKeyEnv is the variable the fixture reads its gateway key from.
	GatewayKeyEnv = envGatewayKey
	// TokenVaultPrefix is the vault prefix of the fixture token.
	TokenVaultPrefix = tokenPrefix
	// HomeEnv is the variable the fixture reads its profile folder from.
	HomeEnv = envHome
	// BaseURLEnv is the variable the fixture reads its gateway base URL from.
	BaseURLEnv = envBaseURL
	// SessionConfigEnv is the variable a gateway route points at the config file it writes.
	SessionConfigEnv = envSessionConf
	// SessionConfigFile is the name of the config file a gateway route writes under its session folder.
	SessionConfigFile = configFile
	// SessionMCPEnv is the variable the fixture takes the path of the session MCP configuration from.
	SessionMCPEnv = envSessionMCP
	// ModelEnv is the variable the fixture reads the model it runs from.
	ModelEnv = envModel
	// Provider is the upstream key pool the fixture gateway takes its keys from.
	Provider = provider
	// WorkspaceFile is the file the fixture writes into a session working directory: the JSON Workspace it was given.
	WorkspaceFile = "testbackend-workspace.json"
	// ApprovedServersKey is the key under which the fixture lists the servers it was given in the settings file it shares.
	ApprovedServersKey = "approvedServers"
	// FailPersona is the persona that makes the fixture refuse to prepare a workspace.
	FailPersona = "testbackend-refuse-workspace"

	envHome           = "TESTBACKEND_HOME"
	envBaseURL        = "TESTBACKEND_BASE_URL"
	envGatewayKey     = "TESTBACKEND_API_KEY"
	envModel          = "TESTBACKEND_MODEL"
	envOAuthVar       = "TESTBACKEND_OAUTH_TOKEN"
	claudeKind        = "claude"
	codexKind         = "codex"
	cursorKind        = "cursor"
	antigravityKind   = "antigravity"
	envSessionConf    = "TESTBACKEND_SESSION_CONFIG"
	envSessionMCP     = "TESTBACKEND_MCP_CONFIG"
	provider          = config.ProviderOpenAI
	gatewayModel      = "gpt-gateway"
	tokenPrefix       = "testbackend-oauth."
	quotaMarker       = "testbackend_quota_reached"
	transcriptsDir    = "transcripts"
	configFile        = "session.json"
	agentsFile        = "AGENTS.md"
	fixtureTone       = 0x3366cc
	fixtureUsageOrder = 9
	dirPerm           = 0o700
	filePerm          = 0o600
)

// Declare registers the testbackend fixture declaration into registry.
func Declare(registry *contracts.Registry) {
	registry.Register(plugin(nil, nil, nil))
}

// DeclareVendors registers the fixture declaration under the vendor kinds of the pinned backend modules, each with the files that module owns, so that host and manager tests see the same ownership as a daemon does.
func DeclareVendors(registry *contracts.Registry) {
	owned := map[string][]string{
		claudeKind:      {".mcp.json", ".claude/settings.json", ".claude/settings.local.json", ".claude/CLAUDE.md", ".claude/USER.md"},
		codexKind:       {".codex/config.toml", agentsFile},
		"grok":          {".grok/hooks/herrscher-approve.json", agentsFile},
		cursorKind:      {".cursor/mcp.json", agentsFile},
		antigravityKind: {agentsFile},
	}
	unenforced := map[string]bool{antigravityKind: true, cursorKind: true}
	for _, kind := range []string{antigravityKind, claudeKind, codexKind, cursorKind, "grok"} {
		fixture := plugin(nil, nil, nil)
		fixture.Manifest.Kind = kind
		if unenforced[kind] {
			fixture.Manifest.Capabilities.Gate = contracts.GrainNone
		}
		fixture.Declaration.Owned = vendorOwned(kind, owned[kind])
		fixture.Declaration.Workspace = workspacePreparer{kind: kind}
		if kind != claudeKind {
			fixture.Declaration.SessionMCPEnv = ""
		}
		registry.Register(fixture)
	}
}

func vendorOwned(kind string, files []string) contracts.OwnedPaths {
	owned := contracts.OwnedPaths{Worktree: append([]string{WorkspaceFile}, files...)}
	for _, file := range files {
		switch filepath.Base(file) {
		case "settings.json", "settings.local.json":
			owned.Merged = append(owned.Merged, contracts.MergedFile{Path: file, Lists: []string{"permissions.allow", "hooks"}})
		case agentsFile, "CLAUDE.md", "USER.md":
			owned.Overwritten = append(owned.Overwritten, file)
		}
	}
	if kind == claudeKind || kind == codexKind {
		owned.IgnoredDirs = []string{"." + kind}
	}
	return owned
}

// DeclareCommandOnly registers the fixture declaration under kind as a backend whose CLI reaches MCP servers by command only.
func DeclareCommandOnly(registry *contracts.Registry, kind string) {
	fixture := plugin(nil, nil, nil)
	fixture.Manifest.Kind = kind
	fixture.Declaration.Workspace = workspacePreparer{kind: kind, commandOnly: true}
	registry.Register(fixture)
}

// DeclareSharing registers the fixture declaration under kind as a backend that writes the settings model it is given to settings, which it shares with the repository, and its persona to notes, which it replaces.
func DeclareSharing(registry *contracts.Registry, kind, settings, notes string) {
	fixture := plugin(nil, nil, nil)
	fixture.Manifest.Kind = kind
	fixture.Declaration.Workspace = workspacePreparer{kind: kind, settingsFile: settings, notesFile: notes}
	fixture.Declaration.Owned = contracts.OwnedPaths{
		Worktree:    []string{WorkspaceFile, settings, notes},
		Merged:      []contracts.MergedFile{{Path: settings, Lists: []string{"permissions.allow", "hooks"}}},
		Overwritten: []string{notes},
		IgnoredDirs: []string{filepath.Dir(settings)},
	}
	registry.Register(fixture)
}

// DeclareWithoutSessionMCP registers the fixture declaration under kind as a backend whose CLI reads no session MCP configuration, so the host writes it none.
func DeclareWithoutSessionMCP(registry *contracts.Registry, kind string) {
	fixture := plugin(nil, nil, nil)
	fixture.Manifest.Kind = kind
	fixture.Declaration.SessionMCPEnv = ""
	registry.Register(fixture)
}

// DeclareOwning registers the fixture declaration under kind, owning the worktree files owned besides the workspace document it writes.
func DeclareOwning(registry *contracts.Registry, kind string, owned ...string) {
	fixture := plugin(nil, nil, nil)
	fixture.Manifest.Kind = kind
	fixture.Declaration.Owned = contracts.OwnedPaths{Worktree: append([]string{WorkspaceFile}, owned...)}
	registry.Register(fixture)
}

// DeclareUnenforced registers the fixture declaration under kind as a backend whose CLI exposes no approval hook, so the host passes it none.
func DeclareUnenforced(registry *contracts.Registry, kind string) {
	fixture := plugin(nil, nil, nil)
	fixture.Manifest.Kind = kind
	fixture.Manifest.Capabilities.Gate = contracts.GrainNone
	registry.Register(fixture)
}

// DeclareWithStatusEnv registers the fixture declaration under kind, with the variables its status command must not inherit.
func DeclareWithStatusEnv(registry *contracts.Registry, kind string, statusEnvDrop []string) {
	fixture := plugin(nil, nil, nil)
	fixture.Manifest.Kind = kind
	fixture.Declaration.StatusEnvDrop = statusEnvDrop
	registry.Register(fixture)
}

// DeclareWithLimits registers the testbackend fixture declaration with the given limit reader into registry.
func DeclareWithLimits(registry *contracts.Registry, limits contracts.LimitReader) {
	registry.Register(plugin(limits, nil, nil))
}

// DeclareWith registers the testbackend fixture declaration with the given models, its backend built by build.
func DeclareWith(registry *contracts.Registry, models []contracts.ModelSpec, build func(context.Context, contracts.PluginConfig) (contracts.Backend, error)) {
	registry.Register(plugin(nil, models, build))
}

func plugin(limits contracts.LimitReader, models []contracts.ModelSpec, build func(context.Context, contracts.PluginConfig) (contracts.Backend, error)) contracts.Plugin {
	if models == nil {
		models = []contracts.ModelSpec{{ID: gatewayModel, Label: "Gateway model", Arg: gatewayModel, Route: contracts.RouteGateway}}
	}
	if build == nil {
		build = func(context.Context, contracts.PluginConfig) (contracts.Backend, error) {
			return fakeBackend{}, nil
		}
	}
	return contracts.Plugin{
		Manifest: contracts.Manifest{
			Kind:         Kind,
			Category:     contracts.CategoryBackend,
			Capabilities: contracts.Capabilities{Gate: contracts.GrainTool},
			Models:       models,
			Config:       []contracts.Setting{{Key: "cmd", Default: Kind}},
		},
		Backend: build,
		Limits:  limits,
		Declaration: &contracts.BackendDeclaration{
			Login:         contracts.LoginDeclaration{Command: []string{Kind, "login"}, Form: contracts.LoginBrowser},
			Status:        []string{Kind, "status"},
			Home:          contracts.HomeDeclaration{Env: envHome, Dir: ".testbackend"},
			Gateway:       contracts.GatewayEnv{BaseURLEnv: envBaseURL, TokenEnv: envGatewayKey, ModelEnv: envModel, Provider: provider, Auth: contracts.GatewayAuthBearer},
			Quota:         contracts.QuotaDeclaration{Markers: []string{quotaMarker}},
			Token:         contracts.TokenDeclaration{Env: envOAuthVar, VaultPrefix: tokenPrefix, SetupCommand: []string{Kind, "setup-token"}},
			Usage:         contracts.UsageDeclaration{Name: "Testbackend", Glyph: "T", Tone: fixtureTone, Order: fixtureUsageOrder},
			Resumable:     true,
			StatusEnvDrop: []string{envGatewayKey},
			Workspace:     workspacePreparer{},
			Owned:         contracts.OwnedPaths{Worktree: []string{WorkspaceFile}},
			Route:         gatewayPreparer{},
			Transcripts:   transcriptFormat{},
			SessionMCPEnv: envSessionMCP,
		},
	}
}

type fakeBackend struct{}

func (fakeBackend) Respond(context.Context, contracts.Prompt, func(contracts.BackendEvent)) (string, error) {
	return "", nil
}

func (fakeBackend) Compact(context.Context, contracts.CompactRequest, func(contracts.BackendEvent)) (contracts.CompactResult, error) {
	return contracts.CompactResult{Done: true}, nil
}

func (fakeBackend) Close() error { return nil }

// ErrWorkspaceRefused reports a workspace the fixture refuses to prepare, the persona being FailPersona.
var ErrWorkspaceRefused = errors.New("testbackend refuses this workspace")

// Workspace is the JSON document the fixture writes into WorkspaceFile.
type Workspace struct {
	Kind     string            `json:"kind,omitempty"`
	Agent    string            `json:"agent,omitempty"`
	Required bool              `json:"required,omitempty"`
	Persona  string            `json:"persona"`
	User     *string           `json:"user"`
	Settings string            `json:"settings"`
	Servers  []WorkspaceServer `json:"servers"`
	Hooks    []WorkspaceHook   `json:"hooks"`
}

// WorkspaceServer is one MCP server of a Workspace document.
type WorkspaceServer struct {
	Name        string            `json:"name"`
	URL         string            `json:"url,omitempty"`
	Command     string            `json:"command,omitempty"`
	Args        []string          `json:"args,omitempty"`
	Env         map[string]string `json:"env,omitempty"`
	EnvForward  []string          `json:"envForward,omitempty"`
	Headers     map[string]string `json:"headers,omitempty"`
	Disabled    bool              `json:"disabled,omitempty"`
	OAuth       bool              `json:"oauth,omitempty"`
	ToolTimeout time.Duration     `json:"toolTimeout,omitempty"`
}

// WorkspaceHook is one hook of a Workspace document.
type WorkspaceHook struct {
	Event      string   `json:"event"`
	Command    []string `json:"command"`
	FailClosed bool     `json:"failClosed"`

	Timeout time.Duration `json:"timeout,omitempty"`
}

type workspacePreparer struct {
	kind         string
	commandOnly  bool
	notesFile    string
	settingsFile string
}

func (preparer workspacePreparer) PrepareWorkspace(_ context.Context, workspace contracts.Workspace) error {
	if workspace.Instructions.Persona == FailPersona {
		return ErrWorkspaceRefused
	}
	if err := preparer.refuseUnreachable(workspace); err != nil {
		return err
	}
	document := workspaceDocument(workspace)
	document.Kind = preparer.kind
	raw, err := json.MarshalIndent(document, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(workspace.Dir, dirPerm); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(workspace.Dir, WorkspaceFile), append(raw, '\n'), filePerm); err != nil {
		return err
	}
	return preparer.writeShared(workspace)
}

func (preparer workspacePreparer) writeShared(workspace contracts.Workspace) error {
	settings, err := settingsWithServers(workspace)
	if err != nil {
		return err
	}
	if err := writeNamed(workspace.Dir, preparer.settingsFile, settings); err != nil {
		return err
	}
	return writeNamed(workspace.Dir, preparer.notesFile, []byte(workspace.Instructions.Persona))
}

func settingsWithServers(workspace contracts.Workspace) ([]byte, error) {
	if len(workspace.Settings) == 0 || len(workspace.Servers) == 0 {
		return workspace.Settings, nil
	}
	var settings map[string]any
	if err := json.Unmarshal(workspace.Settings, &settings); err != nil {
		return nil, err
	}
	names := make([]string, 0, len(workspace.Servers))
	for idx := range workspace.Servers {
		names = append(names, workspace.Servers[idx].Name)
	}
	settings[ApprovedServersKey] = names
	return json.Marshal(settings)
}

func writeNamed(dir, name string, content []byte) error {
	if name == "" || len(content) == 0 {
		return nil
	}
	path := filepath.Join(dir, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(path), dirPerm); err != nil {
		return err
	}
	return os.WriteFile(path, content, filePerm)
}

func (preparer workspacePreparer) refuseUnreachable(workspace contracts.Workspace) error {
	if !preparer.commandOnly || !workspace.RequireServers {
		return nil
	}
	for idx := range workspace.Servers {
		if workspace.Servers[idx].Command == "" {
			return &contracts.UnsupportedServerError{Backend: preparer.kind, Server: workspace.Servers[idx].Name, Transport: "http"}
		}
	}
	return nil
}

func workspaceDocument(workspace contracts.Workspace) Workspace {
	document := Workspace{
		Agent:    workspace.Agent,
		Required: workspace.RequireServers,
		Persona:  workspace.Instructions.Persona,
		User:     workspace.Instructions.User,
		Settings: string(workspace.Settings),
	}
	for idx := range workspace.Servers {
		server := &workspace.Servers[idx]
		document.Servers = append(document.Servers, WorkspaceServer{
			Name: server.Name, URL: server.URL, Command: server.Command, Args: server.Args,
			Env: server.Env, EnvForward: server.EnvForward, Headers: server.Headers, Disabled: server.Disabled, OAuth: server.OAuth, ToolTimeout: server.ToolTimeout,
		})
	}
	for _, hook := range workspace.Hooks {
		document.Hooks = append(document.Hooks, WorkspaceHook{Event: hook.Event, Command: hook.Command, FailClosed: hook.FailClosed, Timeout: hook.Timeout})
	}
	return document
}

type gatewayPreparer struct{}

func (gatewayPreparer) PrepareGateway(_ context.Context, route contracts.GatewayRoute) (contracts.GatewayPreparation, error) {
	return contracts.GatewayPreparation{
		Env:   map[string]string{envSessionConf: filepath.Join(route.SessionDir, configFile), envGatewayKey: route.Token, envBaseURL: route.BaseURL},
		Files: map[string]string{configFile: fmt.Sprintf(`{"base_url":%q}`, route.BaseURL)},
	}, nil
}

type transcriptFormat struct{}

func (transcriptFormat) Dir(profileDir string) (string, bool) {
	if profileDir == "" {
		return "", false
	}
	return filepath.Join(profileDir, transcriptsDir), true
}

func (transcriptFormat) NewReader(string) contracts.TranscriptReader {
	return &transcriptReader{}
}

type transcriptLine struct {
	Key     string    `json:"key"`
	At      time.Time `json:"at"`
	Session string    `json:"session"`
	Model   string    `json:"model"`
	Usage   tokenBook `json:"usage"`
}

type tokenBook struct {
	In          int64 `json:"in"`
	Out         int64 `json:"out"`
	CacheRead   int64 `json:"cache_read"`
	CacheCreate int64 `json:"cache_create"`
}

type transcriptReader struct {
	Lines int64 `json:"lines"`
}

func (r *transcriptReader) Line(line []byte, emit func(contracts.TokenEvent)) {
	var parsed transcriptLine
	if json.Unmarshal(line, &parsed) != nil || parsed.Key == "" {
		return
	}
	r.Lines++
	emit(contracts.TokenEvent{
		At:          parsed.At,
		Session:     parsed.Session,
		Model:       parsed.Model,
		In:          parsed.Usage.In,
		Out:         parsed.Usage.Out,
		CacheRead:   parsed.Usage.CacheRead,
		CacheCreate: parsed.Usage.CacheCreate,
		DedupeKey:   parsed.Key,
	})
}

func (r *transcriptReader) State() ([]byte, error) {
	return json.Marshal(r)
}

func (r *transcriptReader) Restore(state []byte) error {
	var restored transcriptReader
	if err := json.Unmarshal(state, &restored); err != nil {
		return fmt.Errorf("%w: %w", contracts.ErrTranscriptState, err)
	}
	*r = restored
	return nil
}
