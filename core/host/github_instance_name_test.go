package host

import (
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

func TestHostsDifferingOnlyInADotOrADashGetDistinctInstanceNames(t *testing.T) {
	first := gitHubInstanceName(forgeHostNamed(t, "gitlab.example.org"))
	second := gitHubInstanceName(forgeHostNamed(t, "gitlab-example.org"))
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
