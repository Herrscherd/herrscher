package host

import (
	"context"
	"log/slog"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/gateway"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/vault"
)

const showToken = "testbackend-secret-token-0123456789"

func TestBotCredentialMasksTheTokenAndNeverHoldsTheSecret(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	store := agent.NewStore(filepath.Join(t.TempDir(), "agents"))
	environ := []string{agent.BotTokenKey(backendfixture.Kind, "rin") + "=" + showToken}
	host := agentHost{voices: agent.NewDirectory(store, environ, slog.New(slog.DiscardHandler), nil)}
	held, ok := host.botCredential(t.Context(), "rin", backendfixture.Kind)
	if !ok {
		t.Fatal("the held token is not seen")
	}
	if held.Masked != showToken[:tokenHintPrefix]+maskDots {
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
	host := agentHost{voices: agent.NewDirectory(store, nil, slog.New(slog.DiscardHandler), nil)}
	if _, ok := host.botCredential(t.Context(), "rin", backendfixture.Kind); ok {
		t.Fatal("a token is reported for an agent without one")
	}
}

func TestBotCredentialNamesTheVaultOnlyForTheTokenItHolds(t *testing.T) {
	for name, tc := range map[string]struct {
		stored string
		vault  bool
	}{
		"the token in use":              {stored: showToken, vault: true},
		"another token the service won": {stored: "testbackend-older-token-0123456789"},
	} {
		t.Run(name, func(t *testing.T) {
			useVaultState(t)
			key := agent.BotTokenKey(backendfixture.Kind, "rin")
			err := vault.Edit(t.Context(), vault.DefaultDir(), true, func(opened *vault.Editor) error {
				return opened.Set(vault.EnvName(key), vault.EnvKind, tc.stored)
			})
			if err != nil {
				t.Fatal(err)
			}
			store := agent.NewStore(filepath.Join(t.TempDir(), "agents"))
			host := agentHost{voices: agent.NewDirectory(store, []string{key + "=" + showToken}, slog.New(slog.DiscardHandler), nil)}
			held, ok := host.botCredential(t.Context(), "rin", backendfixture.Kind)
			if !ok || held.Vault != tc.vault {
				t.Fatalf("held = %v, vault = %v, want %v", ok, held.Vault, tc.vault)
			}
		})
	}
}

type deskGateway struct {
	placeGateway
	gateway.BotDesk
}

func (deskGateway) BotStanding(context.Context, string, i18n.Language) (gateway.BotStanding, error) {
	return gateway.BotStanding{Handle: "rin-bot"}, nil
}

func TestBotDeskOfPicksTheGatewayOfTheKind(t *testing.T) {
	deps := []Deps{{}, {Gateway: placeGateway{kind: "plain"}}, {Gateway: deskGateway{placeGateway: placeGateway{kind: "desk"}}}}
	desk, found := botDeskOf(deps, "desk")
	if !found {
		t.Fatal("the desk of the running gateway is not found")
	}
	standing, err := desk.BotStanding(t.Context(), "rin", i18n.English)
	if err != nil || standing.Handle != "rin-bot" {
		t.Fatalf("standing = %v, err = %v", standing.Handle, err)
	}
	for _, kind := range []string{"plain", "stopped"} {
		if _, unexpected := botDeskOf(deps, kind); unexpected {
			t.Fatalf("%s has a bot desk", kind)
		}
	}
}
