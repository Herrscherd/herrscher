// Package backendfixture declares the backend fixture the core tests need, without importing any backend module.
package backendfixture

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/config"
)

const (
	// Kind is the backend kind of the fixture.
	Kind = "testbackend"
	// TokenEnv is the variable the fixture reads its OAuth token from.
	TokenEnv = envOAuthToken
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
	// ModelEnv is the variable the fixture reads the model it runs from.
	ModelEnv = envModel
	// Provider is the upstream key pool the fixture gateway takes its keys from.
	Provider = provider

	envHome        = "TESTBACKEND_HOME"
	envBaseURL     = "TESTBACKEND_BASE_URL"
	envGatewayKey  = "TESTBACKEND_API_KEY"
	envModel       = "TESTBACKEND_MODEL"
	envOAuthToken  = "TESTBACKEND_OAUTH_TOKEN"
	envSessionConf = "TESTBACKEND_SESSION_CONFIG"
	provider       = config.ProviderOpenAI
	gatewayModel   = "gpt-gateway"
	tokenPrefix    = "testbackend-oauth."
	quotaMarker    = "testbackend_quota_reached"
	transcriptsDir = "transcripts"
	configFile     = "session.json"
)

// Declare registers the testbackend fixture declaration into registry.
func Declare(registry *contracts.Registry) {
	registry.Register(plugin(nil, nil, nil))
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
			Kind:     Kind,
			Category: contracts.CategoryBackend,
			Models:   models,
			Config:   []contracts.Setting{{Key: "cmd", Default: Kind}},
		},
		Backend: build,
		Limits:  limits,
		Declaration: &contracts.BackendDeclaration{
			Login:         contracts.LoginDeclaration{Command: []string{Kind, "login"}, Form: contracts.LoginBrowser},
			Status:        []string{Kind, "status"},
			Home:          contracts.HomeDeclaration{Env: envHome, Dir: ".testbackend"},
			Gateway:       contracts.GatewayEnv{BaseURLEnv: envBaseURL, TokenEnv: envGatewayKey, ModelEnv: envModel, Provider: provider, Auth: contracts.GatewayAuthBearer},
			Quota:         contracts.QuotaDeclaration{Markers: []string{quotaMarker}},
			Token:         contracts.TokenDeclaration{Env: envOAuthToken, VaultPrefix: tokenPrefix, SetupCommand: []string{Kind, "setup-token"}},
			Usage:         contracts.UsageDeclaration{Name: "Testbackend", Glyph: "T", Tone: 0x3366cc, Order: 9},
			Resumable:     true,
			StatusEnvDrop: []string{envGatewayKey},
			Workspace:     workspacePreparer{},
			Route:         gatewayPreparer{},
			Transcripts:   transcriptFormat{},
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

type workspacePreparer struct{}

func (workspacePreparer) PrepareWorkspace(_ context.Context, workspace contracts.Workspace) error {
	return nil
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
