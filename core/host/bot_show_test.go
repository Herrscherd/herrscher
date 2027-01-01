package host

import (
	"log/slog"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/internal/agent"
)

const showToken = "testbackend-secret-token-0123456789"

func TestBotCredentialMasksTheTokenAndNeverHoldsTheSecret(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	store := agent.NewStore(filepath.Join(t.TempDir(), "agents"))
	environ := []string{agent.BotTokenKey(backendfixture.Kind, "rin") + "=" + showToken}
	host := agentHost{voices: agent.NewDirectory(store, environ, slog.New(slog.DiscardHandler))}
	held, ok := host.botCredential(t.Context(), "rin", backendfixture.Kind)
	if !ok {
		t.Fatal("the held token is not seen")
	}
	if held.Masked != showToken[:tokenHintPrefix]+tokenHintMask {
		t.Fatalf("masked = %q", held.Masked)
	}
	if strings.Contains(held.Masked, showToken[tokenHintPrefix:]) {
		t.Fatalf("masked %q holds the rest of the secret", held.Masked)
	}
	if held.Vault {
		t.Fatal("a token from the environment is not in the vault")
	}
}

func TestBotCredentialIsAbsentForAnAgentWithoutToken(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	store := agent.NewStore(filepath.Join(t.TempDir(), "agents"))
	host := agentHost{voices: agent.NewDirectory(store, nil, slog.New(slog.DiscardHandler))}
	if _, ok := host.botCredential(t.Context(), "rin", backendfixture.Kind); ok {
		t.Fatal("a token is reported for an agent without one")
	}
}
