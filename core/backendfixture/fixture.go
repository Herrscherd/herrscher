// Package backendfixture declares the backend fixtures the core tests need, without importing any backend module.
package backendfixture

import (
	contracts "github.com/Herrscherd/herrscher-contracts"
)

const (
	envClaudeHome   = "CLAUDE_CONFIG_DIR"
	envAnthropicURL = "ANTHROPIC_BASE_URL"
	anthropicKeyVar = "ANTHROPIC_API_KEY"
	envCodexHome    = "CODEX_HOME"
	envCodexURL     = "OPENAI_BASE_URL"
	codexGatewayVar = "CODEX_GATEWAY_TOKEN"
	envGrokHome     = "GROK_HOME"
	loginVerb       = "login"
	statusVerb      = "status"
)

// Declare registers the fixture declarations of the five backends into registry.
func Declare(registry *contracts.Registry) {
	list := plugins()
	for index := range list {
		registry.Register(list[index])
	}
}

func plugins() []contracts.Plugin {
	return []contracts.Plugin{
		backend("claude", &contracts.BackendDeclaration{
			Login:   contracts.LoginDeclaration{Command: []string{"claude", "auth", loginVerb}, Form: contracts.LoginBrowser},
			Status:  []string{"claude", "auth", statusVerb},
			Home:    contracts.HomeDeclaration{Env: envClaudeHome, Dir: ".claude"},
			Gateway: contracts.GatewayEnv{BaseURLEnv: envAnthropicURL, TokenEnv: anthropicKeyVar},
		}),
		backend("codex", &contracts.BackendDeclaration{
			Login:   contracts.LoginDeclaration{Command: []string{"codex", loginVerb}, Form: contracts.LoginBrowser},
			Status:  []string{"codex", loginVerb, statusVerb},
			Home:    contracts.HomeDeclaration{Env: envCodexHome, Dir: ".codex"},
			Gateway: contracts.GatewayEnv{BaseURLEnv: envCodexURL, TokenEnv: codexGatewayVar},
		}),
		backend("cursor", &contracts.BackendDeclaration{
			Login:  contracts.LoginDeclaration{Command: []string{"cursor-agent", loginVerb}, Form: contracts.LoginBrowser},
			Status: []string{"cursor-agent", statusVerb},
		}),
		backend("grok", &contracts.BackendDeclaration{
			Login:  contracts.LoginDeclaration{Command: []string{"grok", loginVerb}, Form: contracts.LoginBrowser},
			Status: []string{"grok", "models"},
			Home:   contracts.HomeDeclaration{Env: envGrokHome, Dir: ".grok"},
		}),
		backend("antigravity", &contracts.BackendDeclaration{
			Login: contracts.LoginDeclaration{Command: []string{"agy", loginVerb}, Form: contracts.LoginBrowser},
		}),
	}
}

func backend(kind string, declaration *contracts.BackendDeclaration) contracts.Plugin {
	return contracts.Plugin{
		Manifest:    contracts.Manifest{Kind: kind, Category: contracts.CategoryBackend},
		Declaration: declaration,
	}
}
