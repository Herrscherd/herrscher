package host

import (
	"errors"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/connectors"
	"github.com/Herrscherd/herrscher/core/connectors/connectorstest"
	"github.com/Herrscherd/herrscher/core/forgeport"
	"github.com/Herrscherd/herrscher/core/internal/issuetrigger"
)

func issueTriggerForges(t *testing.T, agents map[string]connectors.Access) *connectorHost {
	t.Helper()
	registerOnlyForgePlugin(t, githubPlugin(nil))
	catalog := connectors.Open(t.TempDir(), forgeport.KindGitHub)
	instance := connectors.Instance{Name: "forge", Kind: connectorstest.KindKeyed, Folders: []string{"herrscherd/herrscher"}, Agents: agents}
	if err := catalog.Add(t.Context(), instance, map[string]string{"secret": "gh-forge"}, "secret"); err != nil {
		t.Fatalf("Add: %v", err)
	}
	fake := connectorstest.New(t, forgeport.KindGitHub)
	fake.UseKeyedHost("github.com")
	return &connectorHost{families: map[string]*connectorVerbs{
		forgeport.KindGitHub: {service: connectors.NewService(catalog, fake.Connector())},
	}}
}

func issueTriggerTarget(t *testing.T, agent string) issuetrigger.Target {
	t.Helper()
	repo, err := contracts.ParseRepoRef("github.com/herrscherd/herrscher")
	if err != nil {
		t.Fatalf("ParseRepoRef: %v", err)
	}
	return issuetrigger.Target{Repo: repo, Agent: agent}
}

func TestTheIssueTriggerOpenerSendsNoForgeRequestWithoutTheRight(t *testing.T) {
	forges := issueTriggerForges(t, map[string]connectors.Access{"reviewer": connectors.AccessWrite})
	forge, err := issueTriggerOpener(forges)(t.Context(), issueTriggerTarget(t, "karamon"))
	if !errors.Is(err, connectors.ErrRepositoryRefused) {
		t.Fatalf("opener err = %v, want ErrRepositoryRefused: the target agent has no right on the repository", err)
	}
	if forge != nil {
		t.Fatalf("the opener returned a live forge %v to an agent without right", forge)
	}
}

func TestTheIssueTriggerOpenerHandsTheTokenOnlyWithTheTargetAgentsRight(t *testing.T) {
	forges := issueTriggerForges(t, map[string]connectors.Access{"karamon": connectors.AccessRead})
	target := issueTriggerTarget(t, "karamon")
	service, ok := forges.forgeService()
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
