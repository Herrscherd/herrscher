package host

import (
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/connectors/connectorstest"
)

func TestHostsDifferingOnlyInADotOrADashGetDistinctInstanceNames(t *testing.T) {
	fake := connectorstest.New(t, "forge")
	fake.UseOAuth(contracts.OAuthEndpoint{AuthURL: "https://forge.example.org/login", TokenURL: "https://forge.example.org/token", ClientID: "app"})
	fake.UseSignInPages(contracts.ConnectorPages{}, "forge.example.org")
	sign, err := NewSignInConnections("", fake.Connector())
	if err != nil {
		t.Fatal(err)
	}
	first := sign.instanceName(forgeHostNamed(t, "gitlab.example.org"))
	second := sign.instanceName(forgeHostNamed(t, "gitlab-example.org"))
	if first == second {
		t.Fatalf("both hosts are named %q", first)
	}
	for _, name := range []string{first, second} {
		if _, err := contracts.ParseConnectorName(name); err != nil {
			t.Fatalf("ParseConnectorName(%q): %v", name, err)
		}
	}
}

func forgeHostNamed(t *testing.T, text string) contracts.ForgeHost {
	t.Helper()
	host, err := contracts.ParseForgeHost(text)
	if err != nil {
		t.Fatal(err)
	}
	return host
}
