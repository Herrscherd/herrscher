package launchenv_test

import (
	"errors"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/connection"
	"github.com/Herrscherd/herrscher/core/internal/connection/launchenv"
)

func TestSessionCarriesTheStoredTokenAloneAndNoProfile(t *testing.T) {
	d := newDesk(t)
	d.declareWithToken(t, workConnection)
	env := d.session(t, backendfixture.Kind, launchenv.Launch{Connection: workConnection, Person: authz.LocalPersonID})
	if len(env) != 1 || env[backendfixture.TokenEnv] != storedToken {
		t.Fatalf("env = %v, want only %s set to the stored token", env, backendfixture.TokenEnv)
	}
	if _, statErr := os.Stat(d.profiles.Root); !errors.Is(statErr, fs.ErrNotExist) {
		t.Fatalf("accounts dir stat = %v, want no profile written for a token session", statErr)
	}
}

func TestWithoutAStoredTokenTheChosenAccountStillApplies(t *testing.T) {
	d := newDesk(t)
	_, dir := d.profile(t, "perso")
	env := d.session(t, backendfixture.Kind, launchenv.Launch{Connection: "testbackend:perso", Account: "perso", Person: authz.LocalPersonID})
	if _, ok := env[backendfixture.TokenEnv]; ok {
		t.Fatal("no token is stored: the session must not carry one")
	}
	if env[backendfixture.HomeEnv] != dir {
		t.Fatalf("env = %v, want the local profile when no token is stored", env)
	}
}

func TestAConnectionWithoutItsTokenFailsInsteadOfFallingBack(t *testing.T) {
	d := newDesk(t)
	d.defaultProfile(t, "perso")
	launch := launchenv.Launch{Connection: "testbackend:key-1", Person: authz.LocalPersonID}
	access, err := d.prepare(launch).Session(t.Context(), backendfixture.Kind, launchenv.Access{})
	if !errors.Is(err, connection.ErrNoToken) {
		t.Fatalf("err = %v, env = %v; want connection.ErrNoToken, not a fallback to the default account", err, access.Env)
	}
}

func TestATokenIsRefusedToAPersonItIsNotSharedWith(t *testing.T) {
	cases := map[string]string{"relayed": "https://api.tokkind.example", "raw": ""}
	for name, upstream := range cases {
		t.Run(name, func(t *testing.T) {
			registerTokenKind(t, upstream)
			d := newDesk(t)
			d.declareWithToken(t, tokenConnection)
			proxy := d.runProxy(t, nil)
			access, err := d.prepare(launchenv.Launch{Connection: tokenConnection, Session: "s1", Person: ana}).Session(t.Context(), tokenKind, launchenv.Access{})
			if !errors.Is(err, connection.ErrNotShared) {
				t.Fatalf("err = %v, want connection.ErrNotShared", err)
			}
			requireNoSecret(t, access.Env, storedToken)
			if left := proxy.RevokeConnection(tokenConnection); left != 0 {
				t.Fatalf("grants left behind = %d, want 0", left)
			}
		})
	}
}

func TestAConnectionWithoutTokenIsRefusedToAPersonItIsNotSharedWith(t *testing.T) {
	registerTokenKind(t, "")
	d := newDesk(t)
	_, err := d.prepare(launchenv.Launch{Connection: tokenConnection, Session: "s1", Person: ana}).Session(t.Context(), tokenKind, launchenv.Access{})
	if !errors.Is(err, connection.ErrNotShared) {
		t.Fatalf("err = %v, want connection.ErrNotShared before any token read", err)
	}
}

func TestATokenReachesTheUpstreamThroughTheProxyAndNeverTheSession(t *testing.T) {
	upstream := &recordingUpstream{}
	server := httptest.NewServer(upstream)
	t.Cleanup(server.Close)
	registerTokenKind(t, server.URL)
	d := newDesk(t)
	d.declareWithToken(t, tokenConnection)
	journal := newJournalSpy()
	d.runProxy(t, journal)
	env := d.session(t, tokenKind, launchenv.Launch{Connection: tokenConnection, Session: "s1", Person: authz.LocalPersonID})

	if token := env[tokenKindEnv]; !strings.HasPrefix(token, leasedPrefix) {
		t.Fatalf("%s = %q, want a %s grant token", tokenKindEnv, token, leasedPrefix)
	}
	requireNoSecret(t, env, storedToken)
	if status := askProxy(t, env[tokenKindURL], env[tokenKindEnv]); status != http.StatusOK {
		t.Fatalf("call through the grant got %d, want 200", status)
	}
	if got := upstream.received(); len(got) != 1 || got[0] != "Bearer "+storedToken {
		t.Fatalf("upstream Authorization = %q, want the connection token as Bearer", got)
	}
	if call := journal.onlyCall(t); call.Connection != tokenConnection {
		t.Fatalf("journal = %+v, want the call under %s", call, tokenConnection)
	}
}

func TestAReleasedTokenLeaseIsRefused(t *testing.T) {
	upstream := &recordingUpstream{}
	server := httptest.NewServer(upstream)
	t.Cleanup(server.Close)
	registerTokenKind(t, server.URL)
	d := newDesk(t)
	d.declareWithToken(t, tokenConnection)
	d.runProxy(t, nil)
	access, err := d.prepare(launchenv.Launch{Connection: tokenConnection, Session: "s1", Person: authz.LocalPersonID}).Session(t.Context(), tokenKind, launchenv.Access{})
	if err != nil {
		t.Fatal(err)
	}
	access.Release()
	access.Release()
	if status := askProxy(t, access.Env[tokenKindURL], access.Env[tokenKindEnv]); status != http.StatusUnauthorized {
		t.Fatalf("call after the release got %d, want 401", status)
	}
	if got := upstream.received(); len(got) != 0 {
		t.Fatalf("released call reached upstream with %q", got)
	}
}

func TestATokenWithoutADeclaredUpstreamStaysInTheSession(t *testing.T) {
	registerTokenKind(t, "")
	d := newDesk(t)
	d.declareWithToken(t, tokenConnection)
	d.runProxy(t, nil)
	env := d.session(t, tokenKind, launchenv.Launch{Connection: tokenConnection, Session: "s1", Person: authz.LocalPersonID})
	if env[tokenKindEnv] != storedToken {
		t.Fatalf("%s = %q, want the raw token when no upstream is declared", tokenKindEnv, env[tokenKindEnv])
	}
	if _, routed := env[tokenKindURL]; routed {
		t.Fatalf("%s is set without an upstream, want the gateway left alone", tokenKindURL)
	}
}

func TestARawTokenIsRefusedBelowTheAdminLevel(t *testing.T) {
	registerTokenKind(t, "")
	d := newDesk(t)
	d.declareWithToken(t, tokenConnection)
	d.shareWithAna(t, tokenConnection, contracts.LevelRead)
	access, err := d.prepare(launchenv.Launch{Connection: tokenConnection, Session: "s1", Person: ana}).Session(t.Context(), tokenKind, launchenv.Access{})
	if !errors.Is(err, launchenv.ErrRawTokenLevel) {
		t.Fatalf("err = %v, want ErrRawTokenLevel", err)
	}
	requireNoSecret(t, access.Env, storedToken)
}

func TestARawTokenReachesAnAdminShare(t *testing.T) {
	registerTokenKind(t, "")
	d := newDesk(t)
	d.declareWithToken(t, tokenConnection)
	d.shareWithAna(t, tokenConnection, contracts.LevelAdmin)
	env := d.session(t, tokenKind, launchenv.Launch{Connection: tokenConnection, Session: "s1", Person: ana})
	if env[tokenKindEnv] != storedToken {
		t.Fatalf("%s = %q, want the raw token for an admin share", tokenKindEnv, env[tokenKindEnv])
	}
}
