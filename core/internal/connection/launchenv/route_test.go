package launchenv_test

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/internal/connection/launchenv"
)

const (
	gatewayURL   = "https://gw.example/arbor"
	gatewayToken = "nbx-secret-token"
)

func (d *desk) openGateway(baseURL string) {
	d.needs.Gateway = func() (contracts.GatewayCreds, error) { return contracts.NewGatewayCreds(baseURL, gatewayToken) }
}

func gatewayModel(vendor string) launchenv.Model {
	return launchenv.Model{ID: "neublox-banyan", Vendor: vendor, Arg: "glm-4.7", Gateway: true}
}

func (d *desk) route(t *testing.T, launch launchenv.Launch) map[string]string {
	t.Helper()
	access, err := d.prepare(launch).Route(gatewayModel(backendfixture.Kind))
	if err != nil {
		t.Fatalf("Route: %v", err)
	}
	t.Cleanup(access.Release)
	return access.Env
}

func TestARouteWithoutProxyCarriesTheGatewayPairAndTheModel(t *testing.T) {
	d := newDesk(t)
	d.openGateway(gatewayURL)
	env := d.route(t, launchenv.Launch{})
	want := map[string]string{backendfixture.BaseURLEnv: gatewayURL, backendfixture.GatewayKeyEnv: gatewayToken, backendfixture.ModelEnv: "glm-4.7"}
	if len(env) != len(want) {
		t.Fatalf("env = %v, want %v", env, want)
	}
	for name, value := range want {
		if env[name] != value {
			t.Errorf("%s = %q, want %q", name, env[name], value)
		}
	}
}

func TestARouteGoesThroughTheProxyWhenEnabled(t *testing.T) {
	d := newDesk(t)
	d.openGateway(gatewayURL)
	d.runProxy(t, nil)
	env := d.route(t, launchenv.Launch{})
	if !strings.HasPrefix(env[backendfixture.BaseURLEnv], loopback) {
		t.Fatalf("base URL = %q, want the loopback proxy", env[backendfixture.BaseURLEnv])
	}
	if !strings.HasPrefix(env[backendfixture.GatewayKeyEnv], leasedPrefix) {
		t.Fatalf("API key = %q, want a proxy grant", env[backendfixture.GatewayKeyEnv])
	}
	requireNoSecret(t, env, gatewayToken)
}

func TestARouteLeaseNamesTheGatewayTheSessionAndThePerson(t *testing.T) {
	upstream := httptest.NewServer(&recordingUpstream{})
	t.Cleanup(upstream.Close)
	d := newDesk(t)
	d.openGateway(upstream.URL + "/arbor")
	holder := d.watchHolds(nil)
	journal := newJournalSpy()
	d.runProxy(t, journal)
	env := d.route(t, launchenv.Launch{Session: "s1", Person: ana})
	if status := askProxy(t, env[backendfixture.BaseURLEnv], env[backendfixture.GatewayKeyEnv]); status != http.StatusOK {
		t.Fatalf("gateway call: status %d, want 200", status)
	}
	call := journal.onlyCall(t)
	if call.Connection != "gateway:"+backendfixture.Kind || call.Session != "s1" || call.Person != ana || call.Level != contracts.LevelWrite {
		t.Fatalf("call = %+v, want the gateway connection, session s1, person ana, level write", call)
	}
	if holder.asked != 0 {
		t.Fatalf("holder asked %d times, want none for the shared gateway", holder.asked)
	}
}

func TestANativeModelIsNotRouted(t *testing.T) {
	d := newDesk(t)
	d.openGateway(gatewayURL)
	access, err := d.prepare(launchenv.Launch{}).Route(launchenv.Model{ID: "m", Vendor: backendfixture.Kind, Arg: "m"})
	if err != nil {
		t.Fatalf("Route: %v", err)
	}
	if len(access.Env) != 0 {
		t.Fatalf("env = %v, want nothing on a native route", access.Env)
	}
}

func TestARouteWithoutCredentialsFailsClosed(t *testing.T) {
	d := newDesk(t)
	access, err := d.prepare(launchenv.Launch{}).Route(gatewayModel(backendfixture.Kind))
	if !errors.Is(err, errNoGateway) {
		t.Fatalf("err = %v, env = %v; want the missing credentials told", err, access.Env)
	}
	if !strings.Contains(err.Error(), "neublox-banyan") {
		t.Fatalf("err = %q, want the model named", err)
	}
}

func TestABackendWithoutGatewayCannotBeRouted(t *testing.T) {
	d := newDesk(t)
	d.openGateway(gatewayURL)
	access, err := d.prepare(launchenv.Launch{}).Route(gatewayModel("thirdkind"))
	refused, ok := errors.AsType[*launchenv.NotRedirectableError](err)
	if !ok {
		t.Fatalf("err = %v, env = %v; want a NotRedirectableError", err, access.Env)
	}
	if refused.Model != "neublox-banyan" || refused.Backend != "thirdkind" {
		t.Fatalf("refusal = %+v, want the model and the backend named", refused)
	}
}
