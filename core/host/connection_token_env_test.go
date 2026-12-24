package host

import (
	"errors"
	"io/fs"
	"os"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestSessionEnvCarriesTheStoredTokenAndNoProfile(t *testing.T) {
	fx := isolateTokenTest(t)
	fx.declareWithToken(t, "testbackend:work")
	req := BackendRequest{Connection: "testbackend:work", AccountRoot: fx.accounts, Person: state.LocalPersonID, holder: fx.standing()}
	env, release, err := sessionEnv(WithLocalOperator(t.Context()), clitext.NewMessages(), req, backendfixture.Kind, modelRoute{})
	if err != nil {
		t.Fatalf("sessionEnv: %v", err)
	}
	defer release()
	if env[backendfixture.TokenEnv] != tokenSentinel {
		t.Fatalf("%s = %q, want the stored token in the session env", backendfixture.TokenEnv, env[backendfixture.TokenEnv])
	}
	for _, name := range []string{backendfixture.GatewayKeyEnv, backendfixture.HomeEnv} {
		if _, present := env[name]; present {
			t.Fatalf("%s is in a token session env, want it absent: an empty value is still a value for the CLI", name)
		}
	}
	if _, statErr := os.Stat(fx.accounts); !errors.Is(statErr, fs.ErrNotExist) {
		t.Fatalf("accounts dir stat = %v, want no profile written for a token session", statErr)
	}
}

func TestWithoutAStoredTokenTheProfileOptionStillApplies(t *testing.T) {
	fx := isolateTokenTest(t)
	root, _ := profileRoot(t, backendfixture.Kind, "perso")
	req := BackendRequest{Connection: "testbackend:perso", AccountRoot: root, Account: "perso", Person: state.LocalPersonID, holder: fx.standing()}
	env, release, err := sessionEnv(t.Context(), clitext.NewMessages(), req, backendfixture.Kind, modelRoute{})
	if err != nil {
		t.Fatalf("sessionEnv: %v", err)
	}
	defer release()
	if _, ok := env[backendfixture.TokenEnv]; ok {
		t.Fatal("no token is stored: the session must not carry one")
	}
	if env[backendfixture.HomeEnv] == "" {
		t.Fatalf("env = %v, want the local profile when no token is stored", env)
	}
}

func TestTokenEnvCarriesOnlyTheOAuthToken(t *testing.T) {
	env := tokenEnv(contracts.TokenDeclaration{Env: backendfixture.TokenEnv}, tokenSentinel)
	if len(env) != 1 || env[backendfixture.TokenEnv] != tokenSentinel {
		t.Fatalf("token env = %v, want only %s set to the stored token", env, backendfixture.TokenEnv)
	}
}
