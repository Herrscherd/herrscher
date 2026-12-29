package host

import (
	"context"
	"errors"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/forge"
	"github.com/Herrscherd/herrscher-contracts/plugin"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/issuewebhook"
	"github.com/Herrscherd/herrscher/core/internal/sessionforge/sessionforgetest"
	"github.com/Herrscherd/herrscher/core/startupsecret"
)

const secondTestForgeKind = "testforge2"

func registerTwoTestForges(t *testing.T) {
	t.Helper()
	saved := plugin.Default
	t.Cleanup(func() { plugin.Default = saved })
	plugin.Default = plugin.Registry{}
	for _, kind := range []string{sessionforgetest.ForgeKind, secondTestForgeKind} {
		plugin.Register(plugin.Plugin{
			Manifest:         contracts.Manifest{Kind: kind, Category: contracts.CategoryForge},
			ForgeDeclaration: &forge.Declaration{IdentityKey: kind + ".user", Webhook: testIssueWebhook()},
		})
	}
}

func TestTwoForgesRefuseTheIssueWebhookInsteadOfPickingOne(t *testing.T) {
	registerTwoTestForges(t)
	t.Setenv("HERRSCHER_"+envWebhookAddr, "127.0.0.1:0")
	t.Setenv(startupsecret.WebhookSecretVar, "two-forges-secret-0123456789")
	cfg, err := issueWebhookSettings(clitext.NewMessages())
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.Enabled() {
		t.Fatal("issue webhook config not enabled: the test would pass without reaching the declaration check")
	}
	_, err = listenForIssues(context.Background(), clitext.NewMessages(), cfg, nil, discardLogger())
	if !errors.Is(err, issuewebhook.ErrUndeclared) {
		t.Fatalf("listening with two forges = %v, want ErrUndeclared: no forge is chosen by order", err)
	}
}
