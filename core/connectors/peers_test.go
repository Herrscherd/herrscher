package connectors

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/connector"
	"github.com/Herrscherd/herrscher/core/connectors/connectorstest"
)

const peerFamily = "bravo"

func declaredByPeersSetting(settings contracts.PluginConfig) ([]contracts.ConnectorName, error) {
	raw := settings.Get("peers")
	if raw == "" {
		return nil, nil
	}
	var names []contracts.ConnectorName
	for _, word := range strings.Split(raw, ",") {
		name, err := contracts.ParseConnectorName(word)
		if err != nil {
			return nil, err
		}
		names = append(names, name)
	}
	return names, nil
}

type peerHarness struct {
	service Service
	calls   *int
}

func newPeerHarness(t *testing.T, peersSetting string, peerNames ...string) peerHarness {
	t.Helper()
	partDir := filepath.Join(t.TempDir(), "state")
	calls := new(int)
	peer := connectorstest.New(t, peerFamily).Connector().WithHooks(connector.Hooks{
		Peer: func(context.Context, connector.Config, connector.Secrets) (any, error) {
			*calls++
			return "answer", nil
		},
	})
	caller := connectorstest.New(t, testFamily).Connector().WithHooks(connector.Hooks{DeclarePeers: declaredByPeersSetting})
	peerCatalog := Open(partDir, peerFamily)
	for _, name := range peerNames {
		if err := peerCatalog.Add(t.Context(), Instance{Name: name, Kind: connectorstest.KindKeyed}, map[string]string{"secret": testSecret}, "secret"); err != nil {
			t.Fatalf("Add %s: %v", name, err)
		}
	}
	callerCatalog := Open(partDir, testFamily)
	pairs := Instance{Name: "pairs", Kind: connectorstest.KindKeyed, Settings: map[string]string{"peers": peersSetting}}
	if err := callerCatalog.Add(t.Context(), pairs, map[string]string{"secret": testSecret}, "secret"); err != nil {
		t.Fatalf("Add pairs: %v", err)
	}
	return peerHarness{service: NewService(callerCatalog, caller).WithPeerFamilies([]*connector.Connector{peer}), calls: calls}
}

func (h peerHarness) resolve(t *testing.T, raw string) (any, error) {
	t.Helper()
	name, err := contracts.ParseConnectorName(raw)
	if err != nil {
		t.Fatalf("ParseConnectorName(%q): %v", raw, err)
	}
	instance, err := h.service.catalog.Find("pairs")
	if err != nil {
		t.Fatalf("Find pairs: %v", err)
	}
	config, _, err := h.service.inputsOf(instance)
	if err != nil {
		t.Fatalf("inputsOf: %v", err)
	}
	return config.Peers.Peer(t.Context(), name)
}

func TestDeclaredPeerIsResolvedThroughItsConnector(t *testing.T) {
	h := newPeerHarness(t, "bravo", "bravo")
	value, err := h.resolve(t, "bravo")
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	if value != "answer" || *h.calls != 1 {
		t.Fatalf("value %v after %d calls, want answer after 1", value, *h.calls)
	}
}

func TestPeerNotDeclaredIsNeverCalled(t *testing.T) {
	h := newPeerHarness(t, "", "bravo")
	_, err := h.resolve(t, "bravo")
	if !errors.Is(err, connector.ErrPeerNotPermitted) {
		t.Fatalf("err %v, want ErrPeerNotPermitted", err)
	}
	if *h.calls != 0 {
		t.Fatalf("the peer connector was called %d times for an undeclared instance", *h.calls)
	}
}

func TestUndeclaredInstanceIsNeverResolved(t *testing.T) {
	h := newPeerHarness(t, "bravo", "bravo", "voisin")
	_, err := h.resolve(t, "voisin")
	if !errors.Is(err, connector.ErrPeerNotPermitted) {
		t.Fatalf("err %v, want ErrPeerNotPermitted", err)
	}
	if *h.calls != 0 {
		t.Fatalf("the peer connector was called %d times for an undeclared instance", *h.calls)
	}
}

func TestDeclaredPeerAbsentFromTheHostIsReported(t *testing.T) {
	h := newPeerHarness(t, "bravo")
	_, err := h.resolve(t, "bravo")
	if !errors.Is(err, connector.ErrPeerAbsent) {
		t.Fatalf("err %v, want ErrPeerAbsent", err)
	}
	if *h.calls != 0 {
		t.Fatalf("the peer connector was called %d times for an absent instance", *h.calls)
	}
}

func TestRegistrationRefusesADeclaredPeerThatIsAbsent(t *testing.T) {
	absent := newPeerHarness(t, "bravo")
	err := absent.service.CheckPeers(contracts.PluginConfig{Settings: map[string]string{"peers": "bravo"}})
	if !errors.Is(err, connector.ErrPeerAbsent) {
		t.Fatalf("CheckPeers %v, want ErrPeerAbsent", err)
	}
	present := newPeerHarness(t, "", "bravo")
	if err := present.service.CheckPeers(contracts.PluginConfig{Settings: map[string]string{"peers": "bravo"}}); err != nil {
		t.Fatalf("CheckPeers on a held instance: %v", err)
	}
}
