// Package backendfixture declares the backend fixture the core tests need, without importing any backend module.
package backendfixture

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/backend"
	"github.com/Herrscherd/herrscher-contracts/plugin"
)

const (
	// Kind is the backend kind of the fixture.
	Kind = "testbackend"
	// LoginIssuer is the service the fixture login names as its issuer.
	LoginIssuer = "fixture login issuer"
	// KeyIssuer is the service the fixture key names as its issuer.
	KeyIssuer = "fixture key issuer"
	// TokenEnv is the variable the fixture reads its OAuth token from.
	TokenEnv = envOAuthVar
	// Telemetry is the name telemetry gives the upstream key pool of the fixture.
	Telemetry = telemetryName
	// SkillsDir is the directory the fixture loads skills from.
	SkillsDir = skillsDir
	// KeybindingsFile is the key bindings file of the fixture, relative to the home directory.
	KeybindingsFile = keybindingsFile
	// KeybindingsSchema is the URL of the schema of KeybindingsFile.
	KeybindingsSchema = keybindingsSchema
	// KeybindingsDocs is the URL of the documentation of KeybindingsFile.
	KeybindingsDocs = keybindingsDocs
	// KeyAction is an action only the fixture knows.
	KeyAction = "testbackend:dance"
	// KeyContext is a key context only the fixture knows.
	KeyContext = "TestbackendFloor"
	// SettingsFile is the settings file the fixture reads the shell hooks and rules of a project or a home from, a JSON ShellRules.
	SettingsFile = settingsFile
	// MCPConfigExtension is the extension of the MCP configuration files of the fixture, the JSON the host reads after a first line that is not.
	MCPConfigExtension = ".testbackend"
	// ShellTool is the name the fixture CLI gives its shell tool, an alias of Bash.
	ShellTool = "run_shell"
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
	banyanKind        = "banyan"
	cedarKind         = "cedar"
	cypressKind       = "cypress"
	pineKind          = "pine"
	acaciaKind        = "acacia"
	envSessionConf    = "TESTBACKEND_SESSION_CONFIG"
	envSessionMCP     = "TESTBACKEND_MCP_CONFIG"
	provider          = "testpool"
	upstreamURL       = "https://api.testpool.example"
	telemetryName     = "test_pool"
	gatewayModel      = "gum-gateway"
	tokenPrefix       = "testbackend-oauth."
	quotaMarker       = "testbackend_quota_reached"
	transcriptsDir    = "transcripts"
	homeDir           = ".testbackend"
	skillsDir         = homeDir + "/skills"
	keybindingsFile   = homeDir + "/keybindings.json"
	keybindingsSchema = "https://keys.testpool.example/schema.json"
	keybindingsDocs   = "https://keys.testpool.example/docs"
	settingsFile      = homeDir + "/settings.json"
	configFile        = "session.json"
	agentsFile        = "AGENTS.md"
	fixtureTone       = 0x3366cc
	fixtureUsageOrder = 9
	dirPerm           = 0o700
	filePerm          = 0o600
)

// Declare registers the testbackend fixture declaration into registry.
func Declare(registry *plugin.Registry) {
	registry.Register(pluginWith(nil, nil, nil))
}

// DeclarePool registers a backend of the kind provider that takes its keys from the key pool of the same name, which reaches upstream.
func DeclarePool(registry *plugin.Registry, provider string, upstream backend.UpstreamDeclaration) {
	registry.Register(plugin.Plugin{
		Manifest:    contracts.Manifest{Kind: provider, Category: contracts.CategoryBackend},
		Declaration: &backend.Declaration{Gateway: backend.GatewayEnv{Provider: provider}, Upstream: upstream},
	})
}

// DeclareVendors registers the fixture declaration under several kinds, each with files of its own and some without an approval hook, so that host and manager tests see a daemon with several backends.
func DeclareVendors(registry *plugin.Registry) {
	owned := map[string][]string{
		banyanKind:  {".mcp.json", ".banyan/settings.json", ".banyan/settings.local.json", ".banyan/BANYAN.md", ".banyan/USER.md"},
		cedarKind:   {".cedar/config.toml", agentsFile},
		pineKind:    {".pine/hooks/herrscher-approve.json", agentsFile},
		cypressKind: {".cypress/mcp.json", agentsFile},
		acaciaKind:  {agentsFile},
	}
	unenforced := map[string]bool{acaciaKind: true, cypressKind: true}
	for _, kind := range []string{acaciaKind, banyanKind, cedarKind, cypressKind, pineKind} {
		fixture := pluginWith(nil, nil, nil)
		fixture.Manifest.Kind = kind
		if unenforced[kind] {
			fixture.Manifest.Capabilities.Gate = contracts.GrainNone
		}
		fixture.Declaration.Owned = vendorOwned(kind, owned[kind])
		fixture.Declaration.Workspace = workspacePreparer{kind: kind}
		if kind != banyanKind {
			fixture.Declaration.SessionMCPEnv = ""
		}
		registry.Register(fixture)
	}
}

func vendorOwned(kind string, files []string) backend.OwnedPaths {
	owned := backend.OwnedPaths{Worktree: append([]string{WorkspaceFile}, files...)}
	for _, file := range files {
		switch filepath.Base(file) {
		case "settings.json", "settings.local.json":
			owned.Merged = append(owned.Merged, backend.MergedFile{Path: file, Lists: []string{"permissions.allow", "hooks"}})
		case agentsFile, "BANYAN.md", "USER.md":
			owned.Overwritten = append(owned.Overwritten, file)
		}
	}
	if kind == banyanKind || kind == cedarKind {
		owned.IgnoredDirs = []string{"." + kind}
	}
	return owned
}

// DeclareCommandOnly registers the fixture declaration under kind as a backend whose CLI reaches MCP servers by command only.
func DeclareCommandOnly(registry *plugin.Registry, kind string) {
	fixture := pluginWith(nil, nil, nil)
	fixture.Manifest.Kind = kind
	fixture.Declaration.Workspace = workspacePreparer{kind: kind, commandOnly: true}
	registry.Register(fixture)
}

// DeclareOwned registers the fixture declaration under kind with the files it owns, and nothing else.
func DeclareOwned(registry *plugin.Registry, kind string, owned backend.OwnedPaths) {
	fixture := pluginWith(nil, nil, nil)
	fixture.Manifest.Kind = kind
	fixture.Declaration.Owned = owned
	registry.Register(fixture)
}

// DeclareSharing registers the fixture declaration under kind as a backend that writes the settings model it is given to settings, which it shares with the repository, and its persona to notes, which it replaces.
func DeclareSharing(registry *plugin.Registry, kind, settings, notes string) {
	fixture := pluginWith(nil, nil, nil)
	fixture.Manifest.Kind = kind
	fixture.Declaration.Workspace = workspacePreparer{kind: kind, settingsFile: settings, notesFile: notes}
	fixture.Declaration.Owned = backend.OwnedPaths{
		Worktree:    []string{WorkspaceFile, settings, notes},
		Merged:      []backend.MergedFile{{Path: settings, Lists: []string{"permissions.allow", "hooks"}}},
		Overwritten: []string{notes},
		IgnoredDirs: []string{filepath.Dir(settings)},
	}
	registry.Register(fixture)
}

// DeclareWithoutSessionMCP registers the fixture declaration under kind as a backend whose CLI reads no session MCP configuration, so the host writes it none.
func DeclareWithoutSessionMCP(registry *plugin.Registry, kind string) {
	fixture := pluginWith(nil, nil, nil)
	fixture.Manifest.Kind = kind
	fixture.Declaration.SessionMCPEnv = ""
	registry.Register(fixture)
}

// DeclareOwning registers the fixture declaration under kind, owning the worktree files owned besides the workspace document it writes.
func DeclareOwning(registry *plugin.Registry, kind string, owned ...string) {
	fixture := pluginWith(nil, nil, nil)
	fixture.Manifest.Kind = kind
	fixture.Declaration.Owned = backend.OwnedPaths{Worktree: append([]string{WorkspaceFile}, owned...)}
	registry.Register(fixture)
}

// DeclareUnenforced registers the fixture declaration under kind as a backend whose CLI exposes no approval hook, so the host passes it none.
func DeclareUnenforced(registry *plugin.Registry, kind string) {
	fixture := pluginWith(nil, nil, nil)
	fixture.Manifest.Kind = kind
	fixture.Manifest.Capabilities.Gate = contracts.GrainNone
	registry.Register(fixture)
}

// DeclareWithStatusEnv registers the fixture declaration under kind, with the variables its status command must not inherit.
func DeclareWithStatusEnv(registry *plugin.Registry, kind string, statusEnvDrop []string) {
	fixture := pluginWith(nil, nil, nil)
	fixture.Manifest.Kind = kind
	fixture.Declaration.StatusEnvDrop = statusEnvDrop
	registry.Register(fixture)
}

// DeclareWithLimits registers the testbackend fixture declaration with the given limit reader into registry.
func DeclareWithLimits(registry *plugin.Registry, limits contracts.LimitReader) {
	registry.Register(pluginWith(limits, nil, nil))
}

// DeclareWith registers the testbackend fixture declaration, whose discovery answers the given models, its backend built by build.
func DeclareWith(registry *plugin.Registry, models []contracts.ModelSpec, build func(context.Context, contracts.PluginConfig) (backend.Backend, error)) {
	registry.Register(pluginWith(nil, models, build))
}

func pluginWith(limits contracts.LimitReader, models []contracts.ModelSpec, build func(context.Context, contracts.PluginConfig) (backend.Backend, error)) plugin.Plugin {
	if models == nil {
		models = []contracts.ModelSpec{{ID: gatewayModel, Label: "Gateway model", Arg: gatewayModel, Route: contracts.RouteGateway}}
	}
	if build == nil {
		build = func(context.Context, contracts.PluginConfig) (backend.Backend, error) {
			return fakeBackend{}, nil
		}
	}
	return plugin.Plugin{
		Manifest: contracts.Manifest{
			Kind:         Kind,
			Category:     contracts.CategoryBackend,
			Capabilities: contracts.Capabilities{Gate: contracts.GrainTool},
			Config:       []contracts.Setting{{Key: "cmd", Default: Kind}},
		},
		Backend: build,
		Discover: func(context.Context, plugin.DiscoveryAccess) ([]contracts.ModelSpec, error) {
			return models, nil
		},
		Limits: limits,
		Declaration: &backend.Declaration{
			Login:         backend.LoginDeclaration{Command: []string{Kind, "login"}, Form: backend.LoginBrowser, Issuer: LoginIssuer},
			Status:        []string{Kind, "status"},
			Home:          backend.HomeDeclaration{Env: envHome, Dir: homeDir},
			Gateway:       backend.GatewayEnv{BaseURLEnv: envBaseURL, TokenEnv: envGatewayKey, ModelEnv: envModel, Provider: provider, Auth: backend.GatewayAuthBearer},
			Quota:         backend.QuotaDeclaration{Markers: []string{quotaMarker}},
			Token:         backend.TokenDeclaration{Env: envOAuthVar, VaultPrefix: tokenPrefix, SetupCommand: []string{Kind, "setup-token"}, Issuer: KeyIssuer},
			Usage:         backend.UsageDeclaration{Name: "Testbackend", Glyph: "T", Tone: fixtureTone, Order: fixtureUsageOrder},
			Resumable:     true,
			StatusEnvDrop: []string{envGatewayKey},
			Workspace:     workspacePreparer{},
			Owned:         backend.OwnedPaths{Worktree: []string{WorkspaceFile}},
			Route:         gatewayPreparer{},
			Transcripts:   transcriptFormat{},
			SessionMCPEnv: envSessionMCP,
			Approval:      map[string]string{ShellTool: "Bash"},
			Upstream:      backend.UpstreamDeclaration{BaseURL: upstreamURL, Auth: backend.GatewayAuthBearer, Telemetry: telemetryName},
			Conversations: conversationFormat{},
			MCPConfig:     mcpConfigFormat{},
			ShellSettings: shellSettings{},
			SkillsDir:     skillsDir,
			Keybindings: backend.KeybindingsDeclaration{
				Path:      keybindingsFile,
				Actions:   []string{KeyAction},
				Contexts:  []string{KeyContext},
				SchemaURL: keybindingsSchema,
				DocsURL:   keybindingsDocs,
			},
		},
	}
}

type fakeBackend struct{}

func (fakeBackend) Respond(context.Context, contracts.Prompt, func(backend.Event)) (string, error) {
	return "", nil
}

func (fakeBackend) Compact(context.Context, backend.CompactRequest, func(backend.Event)) (backend.CompactResult, error) {
	return backend.CompactResult{Done: true}, nil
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
	AlwaysLoad  bool              `json:"alwaysLoad,omitempty"`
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

func (preparer workspacePreparer) PrepareWorkspace(_ context.Context, workspace backend.Workspace) error {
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

func (preparer workspacePreparer) writeShared(workspace backend.Workspace) error {
	settings, err := settingsWithServers(workspace)
	if err != nil {
		return err
	}
	if err := writeNamed(workspace.Dir, preparer.settingsFile, settings); err != nil {
		return err
	}
	return writeNamed(workspace.Dir, preparer.notesFile, []byte(workspace.Instructions.Persona))
}

func settingsWithServers(workspace backend.Workspace) ([]byte, error) {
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

func (preparer workspacePreparer) refuseUnreachable(workspace backend.Workspace) error {
	if !preparer.commandOnly || !workspace.RequireServers {
		return nil
	}
	for idx := range workspace.Servers {
		if workspace.Servers[idx].Command == "" {
			return &backend.UnsupportedServerError{Backend: preparer.kind, Server: workspace.Servers[idx].Name, Transport: "http"}
		}
	}
	return nil
}

func workspaceDocument(workspace backend.Workspace) Workspace {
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
			Env: server.Env, EnvForward: server.EnvForward, Headers: server.Headers, Disabled: server.Disabled, OAuth: server.OAuth, ToolTimeout: server.ToolTimeout, AlwaysLoad: server.AlwaysLoad,
		})
	}
	for _, hook := range workspace.Hooks {
		document.Hooks = append(document.Hooks, WorkspaceHook{Event: hook.Event, Command: hook.Command, FailClosed: hook.FailClosed, Timeout: hook.Timeout})
	}
	return document
}

type gatewayPreparer struct{}

func (gatewayPreparer) PrepareGateway(_ context.Context, route backend.GatewayRoute) (backend.GatewayPreparation, error) {
	return backend.GatewayPreparation{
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

func (transcriptFormat) NewReader(string) backend.TranscriptReader {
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

func (r *transcriptReader) Line(line []byte, emit func(backend.TokenEvent)) {
	var parsed transcriptLine
	if json.Unmarshal(line, &parsed) != nil || parsed.Key == "" {
		return
	}
	r.Lines++
	emit(backend.TokenEvent{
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
		return fmt.Errorf("%w: %w", backend.ErrTranscriptState, err)
	}
	*r = restored
	return nil
}

type conversationFormat struct{}

func (conversationFormat) File(dir, token string) string {
	return filepath.Join(strings.ReplaceAll(dir, string(filepath.Separator), "-"), token+".jsonl")
}

func (conversationFormat) MessageID(line []byte) string {
	return conversationFields(line)["uuid"]
}

// ErrInvalidTranscriptLine is returned when a transcript line of the fixture backend is not a JSON object.
var ErrInvalidTranscriptLine = errors.New("transcript line is not a JSON object")

func (conversationFormat) Rename(line []byte, token string) ([]byte, error) {
	fields := conversationFields(line)
	if fields == nil {
		return nil, ErrInvalidTranscriptLine
	}
	if fields["sessionId"] == "" {
		return line, nil
	}
	fields["sessionId"] = token
	return json.Marshal(fields)
}

func conversationFields(line []byte) map[string]string {
	var fields map[string]string
	if json.Unmarshal(line, &fields) != nil {
		return nil
	}
	return fields
}

type mcpConfigFormat struct{}

func (mcpConfigFormat) Extension() string { return MCPConfigExtension }

var errNoMCPConfigHeader = errors.New("testbackend MCP configuration has no first line")

func (mcpConfigFormat) Decode(content []byte) ([]byte, error) {
	_, document, found := bytes.Cut(content, []byte{'\n'})
	if !found {
		return nil, errNoMCPConfigHeader
	}
	return document, nil
}

// ShellRules is the JSON document of SettingsFile: the commands run before a shell command, and the shell commands held back.
type ShellRules struct {
	Hooks []string `json:"hooks,omitempty"`
	Held  []string `json:"held,omitempty"`
}

type shellSettings struct{}

func (shellSettings) Files(projectDir, home string) []string {
	var files []string
	for _, dir := range []string{projectDir, home} {
		if dir != "" {
			files = append(files, filepath.Join(dir, filepath.FromSlash(settingsFile)))
		}
	}
	return files
}

func (shellSettings) Hooks(settings []byte) []string {
	var rules ShellRules
	if json.Unmarshal(settings, &rules) != nil {
		return nil
	}
	return rules.Hooks
}

func (shellSettings) Governs(settings []byte, command string) bool {
	var rules ShellRules
	return json.Unmarshal(settings, &rules) != nil || slices.Contains(rules.Held, command)
}
