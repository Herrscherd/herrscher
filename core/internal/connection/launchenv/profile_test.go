package launchenv_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/connection"
	"github.com/Herrscherd/herrscher/core/internal/connection/launchenv"
)

func TestALaunchWithoutAChosenOrDefaultProfileCarriesNothing(t *testing.T) {
	d := newDesk(t)
	d.profile(t, "perso")
	if env := d.session(t, backendfixture.Kind, launchenv.Launch{}); len(env) != 0 {
		t.Fatalf("env = %v, want none", env)
	}
}

func TestTheSessionAccountWinsOverTheVendorDefault(t *testing.T) {
	d := newDesk(t)
	d.defaultProfile(t, "perso")
	_, want := d.profile(t, "boulot")
	if env := d.session(t, backendfixture.Kind, launchenv.Launch{Account: "boulot"}); env[backendfixture.HomeEnv] != want {
		t.Fatalf("%s = %q, want the session profile %q", backendfixture.HomeEnv, env[backendfixture.HomeEnv], want)
	}
}

func TestTheDefaultProfileAppliesWhenTheSessionChoosesNone(t *testing.T) {
	d := newDesk(t)
	want := d.defaultProfile(t, "perso")
	if env := d.session(t, backendfixture.Kind, launchenv.Launch{}); env[backendfixture.HomeEnv] != want {
		t.Fatalf("%s = %q, want the vendor default %q", backendfixture.HomeEnv, env[backendfixture.HomeEnv], want)
	}
}

func TestAGatewayRouteIgnoresTheProfile(t *testing.T) {
	d := newDesk(t)
	d.profile(t, "perso")
	routed := launchenv.Access{Env: map[string]string{backendfixture.BaseURLEnv: "https://gw.example"}}
	access, err := d.prepare(launchenv.Launch{Account: "perso"}).Session(t.Context(), backendfixture.Kind, routed)
	if err != nil {
		t.Fatalf("Session: %v", err)
	}
	if _, ok := access.Env[backendfixture.HomeEnv]; ok || access.Env[backendfixture.BaseURLEnv] != "https://gw.example" {
		t.Fatalf("env = %v, want the gateway pair only", access.Env)
	}
}

func TestALaunchThroughTheProxyHoldsOnlyTheGrant(t *testing.T) {
	d := newDesk(t)
	d.runProxy(t, nil)
	env := d.session(t, backendfixture.Kind, launchenv.Launch{})
	if !strings.HasPrefix(env[backendfixture.BaseURLEnv], loopback) {
		t.Fatalf("base URL = %q, want the loopback proxy", env[backendfixture.BaseURLEnv])
	}
	if !strings.HasPrefix(env[backendfixture.GatewayKeyEnv], leasedPrefix) {
		t.Fatalf("key = %q, want an ephemeral proxy token", env[backendfixture.GatewayKeyEnv])
	}
	requireNoSecret(t, env, realKey)
}

func TestAProfileGoesThroughTheProxyInItsOwnHome(t *testing.T) {
	d := newDesk(t)
	_, dir := d.profile(t, "perso")
	d.runProxy(t, nil)
	env := d.session(t, backendfixture.Kind, launchenv.Launch{Account: "perso"})
	configFile := filepath.Join(dir, "herrscher-proxy", backendfixture.SessionConfigFile)
	if env[backendfixture.SessionConfigEnv] != configFile {
		t.Fatalf("%s = %q, want the config file in the proxy home %q", backendfixture.SessionConfigEnv, env[backendfixture.SessionConfigEnv], configFile)
	}
	if _, ok := env[backendfixture.HomeEnv]; ok {
		t.Fatalf("%s set: the gateway route would replace the proxy home", backendfixture.HomeEnv)
	}
	if !strings.HasPrefix(env[backendfixture.GatewayKeyEnv], leasedPrefix) {
		t.Fatalf("%s = %q, want a proxy grant", backendfixture.GatewayKeyEnv, env[backendfixture.GatewayKeyEnv])
	}
	written, err := os.ReadFile(configFile)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(written), `"base_url":"`+loopback) {
		t.Fatalf("gateway config = %s", written)
	}
}

func TestProviderKeyCallsBelongToTheProviderConnection(t *testing.T) {
	d := newDesk(t)
	proxy := d.runProxy(t, nil)
	d.session(t, backendfixture.Kind, launchenv.Launch{Session: "s1", Person: authz.LocalPersonID})
	if ended := proxy.RevokeConnection(workConnection); ended != 0 {
		t.Fatalf("account connection held %d grants, want none", ended)
	}
	if ended := proxy.RevokeConnection(connection.ProviderID(backendfixture.Provider)); ended != 1 {
		t.Fatalf("provider connection held %d grants, want 1", ended)
	}
}

func TestDeclaredConnectionKeyCallsBelongToTheDeclaredConnection(t *testing.T) {
	const declared = "testbackend:key-1"
	d := newDesk(t)
	d.declareWithToken(t, declared)
	proxy := d.runProxy(t, nil)
	d.session(t, backendfixture.Kind, launchenv.Launch{Session: "s1", Person: authz.LocalPersonID, Connection: declared})
	if ended := proxy.RevokeConnection(connection.ProviderID(backendfixture.Provider)); ended != 0 {
		t.Fatalf("provider connection held %d grants, want none", ended)
	}
	if ended := proxy.RevokeConnection(declared); ended != 1 {
		t.Fatalf("declared connection held %d grants, want 1", ended)
	}
}
