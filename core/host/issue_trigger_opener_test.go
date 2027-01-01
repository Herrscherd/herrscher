package host

import (
	"errors"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/forge"
	"github.com/Herrscherd/herrscher/core/connectors"
	"github.com/Herrscherd/herrscher/core/connectors/connectorstest"
	"github.com/Herrscherd/herrscher/core/internal/connection/hosted"
	"github.com/Herrscherd/herrscher/core/internal/issuetrigger"
	"github.com/Herrscherd/herrscher/core/internal/sessionforge/sessionforgetest"
)

func issueTriggerForges(t *testing.T, agents map[string]connectors.Access) *hosted.Families {
	t.Helper()
	registerOnlyForgePlugin(t, testForgePlugin(nil))
	catalog := connectors.Open(t.TempDir(), sessionforgetest.ForgeKind)
	instance := connectors.Instance{Name: "forge", Kind: connectorstest.KindKeyed, Folders: []string{"herrscherd/herrscher"}, Agents: agents}
	if err := catalog.Add(t.Context(), instance, map[string]string{"secret": "gh-forge"}, "secret"); err != nil {
		t.Fatalf("Add: %v", err)
	}
	fake := connectorstest.New(t, sessionforgetest.ForgeKind)
	fake.UseKeyedHost("forge.example.test")
	return hostOfService(connectors.NewService(catalog, fake.Connector()))
}

func issueTriggerTarget(t *testing.T, agent string) issuetrigger.Target {
	t.Helper()
	repo, err := forge.ParseRepoRef("forge.example.test/herrscherd/herrscher")
	if err != nil {
		t.Fatalf("ParseRepoRef: %v", err)
	}
	return issuetrigger.Target{Repo: repo, Agent: agent}
}

func TestTheIssueTriggerOpenerSendsNoForgeRequestWithoutTheRight(t *testing.T) {
	forges := issueTriggerForges(t, map[string]connectors.Access{"reviewer": connectors.AccessWrite})
	codeForge, err := issueTriggerOpener(forges)(t.Context(), issueTriggerTarget(t, "karamon"))
	if !errors.Is(err, connectors.ErrRepositoryRefused) {
		t.Fatalf("opener err = %v, want ErrRepositoryRefused: the target agent has no right on the repository", err)
	}
	if codeForge != nil {
		t.Fatalf("the opener returned a live forge %v to an agent without right", codeForge)
	}
}

func TestTheIssueTriggerOpenerHandsTheTokenOnlyWithTheTargetAgentsRight(t *testing.T) {
	forges := issueTriggerForges(t, map[string]connectors.Access{"karamon": connectors.AccessRead})
	target := issueTriggerTarget(t, "karamon")
	service, ok := forges.Forge()
	if !ok {
		t.Fatal("no forge service")
	}
	caller := connectors.Caller{Session: issueTriggerSession, Incarnation: issueTriggerSession, Agent: target.Agent}
	creds, err := service.ForgeCredentials(t.Context(), caller, target.Repo, contracts.EffectRead)
	if err != nil {
		t.Fatalf("ForgeCredentials with the target agent's right: %v", err)
	}
	token, err := creds.Token(t.Context(), target.Repo.Host())
	if err != nil {
		t.Fatalf("Token: %v", err)
	}
	if token.Secret() != "gh-forge" {
		t.Fatalf("token = %q, want the connection's secret", token.Secret())
	}
}
