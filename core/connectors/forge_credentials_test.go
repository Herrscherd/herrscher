package connectors

import (
	"context"
	"errors"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/connectors/connectorstest"
	"github.com/Herrscherd/herrscher/core/internal/oauthflow"
)

const settingHost = "host"

func keyedConnection(name string, repos []string, agents map[string]Access) Instance {
	return Instance{Name: name, Kind: connectorstest.KindKeyed, Folders: repos, Agents: agents}
}

func serviceWithSecrets(t *testing.T, secrets map[string]string, instances ...Instance) Service {
	t.Helper()
	fake := connectorstest.New(t, testFamily)
	fake.UseKeyedHost("forge.example.test")
	catalog := Open(t.TempDir(), testFamily)
	for _, instance := range instances {
		var stored map[string]string
		if instance.Kind == connectorstest.KindKeyed {
			stored = map[string]string{"secret": secrets[instance.Name]}
		}
		if err := catalog.Add(t.Context(), instance, stored, "secret"); err != nil {
			t.Fatalf("Add(%s): %v", instance.Name, err)
		}
	}
	return NewService(catalog, fake.Connector())
}

func forgeRepo(t *testing.T, text string) contracts.ForgeRepoRef {
	t.Helper()
	repo, err := contracts.ParseRepoRef(text)
	if err != nil {
		t.Fatalf("ParseRepoRef(%q): %v", text, err)
	}
	return repo
}

func testForgeHost(t *testing.T) contracts.ForgeHost {
	t.Helper()
	host, err := contracts.ParseForgeHost("forge.example.test")
	if err != nil {
		t.Fatalf("ParseForgeHost: %v", err)
	}
	return host
}

func TestAnAdmittedAgentGetsTheTokenOfTheInstanceCoveringTheRepository(t *testing.T) {
	caller := Caller{Session: "s1", Incarnation: "inc_s1", Agent: "karamon"}
	service := serviceWithSecrets(t, map[string]string{"forge": "forge-secret"},
		keyedConnection("forge", []string{"Herrscherd/Herrscher"}, map[string]Access{"karamon": AccessWrite}))
	creds, err := service.ForgeCredentials(t.Context(), caller, forgeRepo(t, "forge.example.test/herrscherd/herrscher"), contracts.EffectWrite)
	if err != nil {
		t.Fatalf("ForgeCredentials: %v", err)
	}
	token, err := creds.Token(t.Context(), testForgeHost(t))
	if err != nil {
		t.Fatalf("Token: %v", err)
	}
	if token.Secret() != "forge-secret" {
		t.Fatalf("token = %q, want the secret of the admitted instance", token.Secret())
	}
}

func TestAnInstanceNotAdmittedForTheLevelGivesNoCredentials(t *testing.T) {
	caller := Caller{Session: "s1", Incarnation: "inc_s1", Agent: "karamon"}
	service := serviceWithSecrets(t, map[string]string{"forge": "forge-secret"},
		keyedConnection("forge", []string{"herrscherd/herrscher"}, map[string]Access{"karamon": AccessRead}))
	creds, err := service.ForgeCredentials(t.Context(), caller, forgeRepo(t, "forge.example.test/herrscherd/herrscher"), contracts.EffectWrite)
	if !errors.Is(err, ErrRepositoryRefused) {
		t.Fatalf("err = %v, want ErrRepositoryRefused", err)
	}
	if creds != nil {
		t.Fatalf("credentials returned with a refusal: %v", creds)
	}
}

func TestARepositoryOutsideTheFoldersGivesNoCredentials(t *testing.T) {
	caller := Caller{Session: "s1", Incarnation: "inc_s1", Agent: "karamon"}
	service := serviceWithSecrets(t, map[string]string{"forge": "forge-secret"},
		keyedConnection("forge", []string{"herrscherd/herrscher"}, map[string]Access{"karamon": AccessSend}))
	if _, err := service.ForgeCredentials(t.Context(), caller, forgeRepo(t, "forge.example.test/herrscherd/other"), contracts.EffectRead); !errors.Is(err, ErrRepositoryRefused) {
		t.Fatalf("err = %v, want ErrRepositoryRefused for a repository outside Folders", err)
	}
}

func TestAnOperatorWithoutACoveringConnectionGetsNoCredentials(t *testing.T) {
	service := serviceWithSecrets(t, map[string]string{"forge": "forge-secret"},
		keyedConnection("forge", []string{"herrscherd/herrscher"}, nil))
	if _, err := service.ForgeCredentials(t.Context(), Operator(), forgeRepo(t, "forge.example.test/herrscherd/other"), contracts.EffectRead); !errors.Is(err, ErrRepositoryRefused) {
		t.Fatalf("err = %v, want ErrRepositoryRefused for the operator with no covering connection", err)
	}
}

func TestAnInstanceWithoutItsSecretGivesNoCredentials(t *testing.T) {
	caller := Caller{Session: "s1", Incarnation: "inc_s1", Agent: "karamon"}
	fake := connectorstest.New(t, testFamily)
	fake.UseKeyedHost("forge.example.test")
	catalog := Open(t.TempDir(), testFamily)
	instance := Instance{Name: "forge", Kind: connectorstest.KindKeyed, Folders: []string{"herrscherd/herrscher"}, Agents: map[string]Access{"karamon": AccessRead}}
	if err := catalog.Add(t.Context(), instance, nil, "secret"); err != nil {
		t.Fatalf("Add: %v", err)
	}
	service := NewService(catalog, fake.Connector())
	creds, err := service.ForgeCredentials(t.Context(), caller, forgeRepo(t, "forge.example.test/herrscherd/herrscher"), contracts.EffectRead)
	if err == nil {
		_, err = creds.Token(t.Context(), testForgeHost(t))
	}
	if !errors.Is(err, contracts.ErrForgeNotConnected) {
		t.Fatalf("err = %v, want ErrForgeNotConnected for an instance holding no secret", err)
	}
}

func TestTheTokenIsNeverGivenForAnotherForgeHost(t *testing.T) {
	caller := Caller{Session: "s1", Incarnation: "inc_s1", Agent: "karamon"}
	service := serviceWithSecrets(t, map[string]string{"forge": "forge-secret"},
		keyedConnection("forge", []string{"herrscherd/herrscher"}, map[string]Access{"karamon": AccessRead}))
	creds, err := service.ForgeCredentials(t.Context(), caller, forgeRepo(t, "forge.example.test/herrscherd/herrscher"), contracts.EffectRead)
	if err != nil {
		t.Fatalf("ForgeCredentials: %v", err)
	}
	other, err := contracts.ParseForgeHost("second.example.test")
	if err != nil {
		t.Fatalf("ParseForgeHost: %v", err)
	}
	token, err := creds.Token(t.Context(), other)
	if !errors.Is(err, contracts.ErrForgeNotConnected) {
		t.Fatalf("Token for another host: err = %v, want ErrForgeNotConnected", err)
	}
	if token.Valid() {
		t.Fatalf("Token for another host returned a usable token")
	}
}

func TestAnAgentNeverReceivesAnotherInstancesToken(t *testing.T) {
	caller := Caller{Session: "s1", Incarnation: "inc_s1", Agent: "karamon"}
	service := serviceWithSecrets(t, map[string]string{"alpha": "gh-alpha", "omega": "gh-omega"},
		keyedConnection("alpha", []string{"herrscherd/herrscher"}, map[string]Access{"karamon": AccessNone}),
		keyedConnection("omega", []string{"herrscherd/herrscher"}, map[string]Access{"karamon": AccessRead}))
	creds, err := service.ForgeCredentials(t.Context(), caller, forgeRepo(t, "forge.example.test/herrscherd/herrscher"), contracts.EffectRead)
	if err != nil {
		t.Fatalf("ForgeCredentials: %v", err)
	}
	token, err := creds.Token(t.Context(), testForgeHost(t))
	if err != nil {
		t.Fatalf("Token: %v", err)
	}
	if token.Secret() != "gh-omega" {
		t.Fatalf("token = %q, want the admitted instance's own secret", token.Secret())
	}
}

func TestARefusalCarriesNoSecret(t *testing.T) {
	caller := Caller{Session: "s1", Incarnation: "inc_s1", Agent: "karamon"}
	service := serviceWithSecrets(t, map[string]string{"forge": "forge-secret"},
		keyedConnection("forge", []string{"herrscherd/herrscher"}, map[string]Access{"karamon": AccessRead}))
	_, err := service.ForgeCredentials(t.Context(), caller, forgeRepo(t, "forge.example.test/herrscherd/herrscher"), contracts.EffectSend)
	if err == nil || strings.Contains(err.Error(), "forge-secret") {
		t.Fatalf("err = %v, want a refusal that carries no secret", err)
	}
}

func hostedConnection(host string, repos []string, agents map[string]Access) Instance {
	instance := keyedConnection("forge", repos, agents)
	if host != "" {
		instance.Settings = map[string]string{settingHost: host}
	}
	return instance
}

func TestARepositoryOnAnotherHostIsRefusedWithoutAnyToken(t *testing.T) {
	caller := Caller{Session: "s1", Incarnation: "inc_s1", Agent: "karamon"}
	refused := []string{
		"second.example.test/herrscherd/herrscher",
		"api.forge.example.test/herrscherd/herrscher",
		"forge.example.test.evil.example/herrscherd/herrscher",
		"evilforge.example.test/herrscherd/herrscher",
		"forge.example.test:8443/herrscherd/herrscher",
		"g1thub.com/herrscherd/herrscher",
		"forgeb.example.test/herrscherd/herrscher",
	}
	for _, raw := range refused {
		t.Run(raw, func(t *testing.T) {
			service := serviceWithSecrets(t, map[string]string{"forge": "forge-secret"},
				hostedConnection("", []string{"herrscherd/herrscher"}, map[string]Access{"karamon": AccessWrite}))
			repo, err := contracts.ParseRepoRef(raw)
			if err != nil {
				return
			}
			creds, err := service.ForgeCredentials(t.Context(), caller, repo, contracts.EffectWrite)
			if !errors.Is(err, ErrRepositoryRefused) {
				t.Fatalf("err = %v, want ErrRepositoryRefused for another host", err)
			}
			if creds != nil {
				t.Fatalf("credentials returned for another host: %v", creds)
			}
		})
	}
}

func TestANonAsciiHomographOfTheHostNeverReachesTheConnection(t *testing.T) {
	if _, err := contracts.ParseRepoRef("gіthub.com/herrscherd/herrscher"); !errors.Is(err, contracts.ErrInvalidRepoRef) {
		t.Fatalf("ParseRepoRef(cyrillic i) err = %v, want ErrInvalidRepoRef", err)
	}
}

func TestTheSameHostWrittenInAnotherCaseIsTheSameConnection(t *testing.T) {
	caller := Caller{Session: "s1", Incarnation: "inc_s1", Agent: "karamon"}
	service := serviceWithSecrets(t, map[string]string{"forge": "forge-secret"},
		hostedConnection("", []string{"herrscherd/herrscher"}, map[string]Access{"karamon": AccessRead}))
	creds, err := service.ForgeCredentials(t.Context(), caller, forgeRepo(t, "Forge.example.test/herrscherd/herrscher"), contracts.EffectRead)
	if err != nil {
		t.Fatalf("ForgeCredentials: %v", err)
	}
	if _, err := creds.Token(t.Context(), testForgeHost(t)); err != nil {
		t.Fatalf("Token: %v", err)
	}
}

func TestAConnectionOnAnEnterpriseHostServesOnlyThatHost(t *testing.T) {
	caller := Caller{Session: "s1", Incarnation: "inc_s1", Agent: "karamon"}
	service := serviceWithSecrets(t, map[string]string{"forge": "forge-secret"},
		hostedConnection("forge.example.com:8443", []string{"herrscherd/herrscher"}, map[string]Access{"karamon": AccessRead}))
	if _, err := service.ForgeCredentials(t.Context(), caller, forgeRepo(t, "forge.example.test/herrscherd/herrscher"), contracts.EffectRead); !errors.Is(err, ErrRepositoryRefused) {
		t.Fatalf("forge.example.test repository on an Enterprise connection: err = %v, want ErrRepositoryRefused", err)
	}
	creds, err := service.ForgeCredentials(t.Context(), caller, forgeRepo(t, "forge.example.com:8443/herrscherd/herrscher"), contracts.EffectRead)
	if err != nil {
		t.Fatalf("ForgeCredentials on the Enterprise host: %v", err)
	}
	host, err := contracts.ParseForgeHost("forge.example.com:8443")
	if err != nil {
		t.Fatalf("ParseForgeHost: %v", err)
	}
	if _, err := creds.Token(t.Context(), host); err != nil {
		t.Fatalf("Token on the Enterprise host: %v", err)
	}
}

func TestAHostWithATrailingDotIsRefusedAtParsing(t *testing.T) {
	if _, err := contracts.ParseRepoRef("forge.example.test./herrscherd/herrscher"); !errors.Is(err, contracts.ErrInvalidRepoRef) {
		t.Fatalf("ParseRepoRef(trailing dot) err = %v, want ErrInvalidRepoRef", err)
	}
}

func TestAHostWithUserinfoIsRefusedAtParsing(t *testing.T) {
	if _, err := contracts.ParseRepoRef("karamon@forge.example.test/herrscherd/herrscher"); !errors.Is(err, contracts.ErrInvalidRepoRef) {
		t.Fatalf("ParseRepoRef(userinfo) err = %v, want ErrInvalidRepoRef", err)
	}
}

func TestAnExplicitDefaultPortIsTheSameForgeHost(t *testing.T) {
	caller := Caller{Session: "s1", Incarnation: "inc_s1", Agent: "karamon"}
	service := serviceWithSecrets(t, map[string]string{"forge": "forge-secret"},
		hostedConnection("", []string{"herrscherd/herrscher"}, map[string]Access{"karamon": AccessRead}))
	creds, err := service.ForgeCredentials(t.Context(), caller, forgeRepo(t, "forge.example.test:443/herrscherd/herrscher"), contracts.EffectRead)
	if err != nil {
		t.Fatalf("ForgeCredentials on forge.example.test:443: %v", err)
	}
	if _, err := creds.Token(t.Context(), testForgeHost(t)); err != nil {
		t.Fatalf("Token on forge.example.test:443: %v", err)
	}
}

func TestAnExplicitPortNotRegisteredOnTheConnectionIsRefused(t *testing.T) {
	caller := Caller{Session: "s1", Incarnation: "inc_s1", Agent: "karamon"}
	service := serviceWithSecrets(t, map[string]string{"forge": "forge-secret"},
		hostedConnection("forge.example.com:8443", []string{"herrscherd/herrscher"}, map[string]Access{"karamon": AccessRead}))
	creds, err := service.ForgeCredentials(t.Context(), caller, forgeRepo(t, "forge.example.com:9443/herrscherd/herrscher"), contracts.EffectRead)
	if !errors.Is(err, ErrRepositoryRefused) {
		t.Fatalf("err = %v, want ErrRepositoryRefused for a port the connection does not register", err)
	}
	if creds != nil {
		t.Fatalf("credentials returned for an unregistered port: %v", creds)
	}
}

func TestTheIssueTriggerIdentityGetsNoRightOfItsOwn(t *testing.T) {
	trigger := Caller{Session: "issue-trigger", Incarnation: "issue-trigger", Agent: "karamon"}
	service := serviceWithSecrets(t, map[string]string{"forge": "forge-secret"},
		hostedConnection("", []string{"herrscherd/herrscher"}, map[string]Access{"reviewer": AccessWrite}))
	creds, err := service.ForgeCredentials(t.Context(), trigger, forgeRepo(t, "forge.example.test/herrscherd/herrscher"), contracts.EffectRead)
	if !errors.Is(err, ErrRepositoryRefused) {
		t.Fatalf("err = %v, want ErrRepositoryRefused: the target agent has no right on the repository", err)
	}
	if creds != nil {
		t.Fatalf("the trigger got credentials: %v", creds)
	}
}

func TestTheIssueTriggerIdentityActsWithTheRightOfTheTargetAgentOnly(t *testing.T) {
	trigger := Caller{Session: "issue-trigger", Incarnation: "issue-trigger", Agent: "karamon"}
	service := serviceWithSecrets(t, map[string]string{"forge": "forge-secret"},
		hostedConnection("", []string{"herrscherd/herrscher"}, map[string]Access{"karamon": AccessRead}))
	if _, err := service.ForgeCredentials(t.Context(), trigger, forgeRepo(t, "forge.example.test/herrscherd/herrscher"), contracts.EffectRead); err != nil {
		t.Fatalf("read by the target agent: %v", err)
	}
	if _, err := service.ForgeCredentials(t.Context(), trigger, forgeRepo(t, "forge.example.test/herrscherd/herrscher"), contracts.EffectWrite); !errors.Is(err, ErrRepositoryRefused) {
		t.Fatalf("write by the target agent with a read right: err = %v, want ErrRepositoryRefused", err)
	}
}

func TestTwoHostsCoveringOneFolderGiveEachHostItsOwnToken(t *testing.T) {
	caller := Caller{Session: "s1", Incarnation: "inc_s1", Agent: "karamon"}
	agents := map[string]Access{"karamon": AccessWrite}
	second := keyedConnection("second", []string{"herrscherd/herrscher"}, agents)
	second.Settings = map[string]string{settingHost: "second.example.test"}
	forgeConn := keyedConnection("testforge", []string{"herrscherd/herrscher"}, agents)
	service := serviceWithSecrets(t, map[string]string{"second": "gl-token", "testforge": "gh-token"}, second, forgeConn)

	creds, err := service.ForgeCredentials(t.Context(), caller, forgeRepo(t, "second.example.test/herrscherd/herrscher"), contracts.EffectWrite)
	if err != nil {
		t.Fatalf("ForgeCredentials for the second host: %v", err)
	}
	token, err := creds.Token(t.Context(), forgeHost(t, "second.example.test"))
	if err != nil {
		t.Fatalf("Token: %v", err)
	}
	if token.Secret() != "gl-token" {
		t.Fatalf("token = %q, want the second connection's secret", token.Secret())
	}
}

func forgeHost(t *testing.T, text string) contracts.ForgeHost {
	t.Helper()
	host, err := contracts.ParseForgeHost(text)
	if err != nil {
		t.Fatal(err)
	}
	return host
}

type unreachableSecrets struct {
	contracts.ConnectorSecrets

	err error
}

func (s unreachableSecrets) Secret(context.Context, string) (contracts.ConnectorSecret, error) {
	return contracts.ConnectorSecret{}, s.err
}

func TestAnUnreachableTokenServiceIsAnErrorNotAnAbsentConnection(t *testing.T) {
	outage := errors.New("dial tcp: connection refused")
	creds := boundForgeCredentials{host: testForgeHost(t), key: "access", secrets: unreachableSecrets{err: outage}}
	_, err := creds.Token(t.Context(), testForgeHost(t))
	if !errors.Is(err, outage) {
		t.Fatalf("Token err = %v, want the outage itself so callers do not read it as a missing connection", err)
	}
	if errors.Is(err, contracts.ErrForgeNotConnected) {
		t.Fatalf("Token err = %v, an outage must not be reported as ErrForgeNotConnected", err)
	}
}

func TestARefusedTokenIsStillAnAbsentConnection(t *testing.T) {
	refusal := errors.Join(oauthflow.ErrReconnect)
	creds := boundForgeCredentials{host: testForgeHost(t), key: "access", secrets: unreachableSecrets{err: refusal}}
	if _, err := creds.Token(t.Context(), testForgeHost(t)); !errors.Is(err, contracts.ErrForgeNotConnected) {
		t.Fatalf("Token err = %v, want ErrForgeNotConnected for a refused token", err)
	}
}
