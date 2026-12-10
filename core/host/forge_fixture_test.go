package host

import (
	"context"
	"errors"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/connectors/connectorstest"
)

var errTestForgeUnused = errors.New("test forge is not dialled")

const testForgeKind = "testforge"

func registerTestForge(t *testing.T, fake *connectorstest.Fake) {
	t.Helper()
	saved := contracts.Default
	t.Cleanup(func() { contracts.Default = saved })
	var kept contracts.Registry
	plugins := saved.Plugins()
	for i := range plugins {
		if plugins[i].Manifest.Kind != testForgeKind {
			kept.Register(plugins[i])
		}
	}
	contracts.Default = kept
	contracts.Register(contracts.Plugin{
		Manifest: contracts.Manifest{Kind: testForgeKind, Category: contracts.CategoryForge},
		Forge: func(context.Context, contracts.PluginConfig, contracts.ForgeHost, contracts.ForgeCredentials) (contracts.Forge, error) {
			return nil, errTestForgeUnused
		},
		ForgeDeclaration: &contracts.ForgeDeclaration{IdentityKey: "testforge.user"},
		Connector:        fake.Connector(),
	})
}

func testIssueWebhook() *contracts.IssueWebhook {
	return &contracts.IssueWebhook{
		Route:           "/webhooks/test",
		EventHeader:     "X-Test-Event",
		DeliveryHeader:  "X-Test-Delivery",
		SignatureHeader: "X-Test-Signature",
		SignaturePrefix: "sha256=",
		Parse: func(string, []byte) (contracts.IssueAnnouncement, bool, error) {
			return contracts.IssueAnnouncement{}, false, nil
		},
	}
}

func registerTestForgeHost(t *testing.T) {
	t.Helper()
	fake := connectorstest.New(t, testForgeKind)
	fake.UseKeyedHost("forge.example.test")
	registerTestForge(t, fake)
}
