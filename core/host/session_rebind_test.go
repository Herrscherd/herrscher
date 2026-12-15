package host

import (
	"path/filepath"
	"slices"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/internal/state"
)

type kindedGateway struct {
	fakeGateway
	kind string
}

func (g kindedGateway) Manifest() contracts.Manifest { return contracts.Manifest{Kind: g.kind} }

func kindedDep(kind string) Deps {
	return Deps{Gateway: kindedGateway{kind: kind}}
}

func boundKinds(driver *sessionDriver) []string {
	var kinds []string
	for _, gw := range driver.boundGateways() {
		kinds = append(kinds, gw.Gateway.Manifest().Kind)
	}
	return kinds
}

func TestRebindFollowsTheStoreOnALiveSession(t *testing.T) {
	st := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	if err := st.AddSessionInSlot(state.Session{Person: state.LocalPersonID, Name: "alpha", Gateways: []string{"telegram"}}, nil); err != nil {
		t.Fatal(err)
	}
	driver := newSessionDriver(newHostMessages(), nil, "alpha", boundGateways([]Deps{kindedDep("telegram"), kindedDep("discord")}, []string{"telegram"}), nil, nil, nil)
	table := newSessionTable(newHostMessages(), nil, nil, nil)
	table.gateways = []Deps{kindedDep("telegram"), kindedDep("discord")}
	table.register("alpha", driver)

	if _, err := st.FollowSessionGateway("alpha", "discord", followLevelAll, false); err != nil {
		t.Fatalf("mirror: %v", err)
	}
	if !table.Rebind(st, "alpha") {
		t.Fatal("Rebind reported no live session for alpha")
	}
	if got := boundKinds(driver); !slices.Equal(got, []string{"telegram", "discord"}) {
		t.Fatalf("after mirror the driver is bound to %v, want telegram and discord", got)
	}

	if _, err := st.FollowSessionGateway("alpha", "discord", followAgreement, true); err != nil {
		t.Fatalf("transfer: %v", err)
	}
	table.Rebind(st, "alpha")
	if got := boundKinds(driver); !slices.Equal(got, []string{"discord"}) {
		t.Fatalf("after transfer the driver is bound to %v, want only discord", got)
	}
}

func TestRebindReportsNoLiveSession(t *testing.T) {
	st := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	if err := st.AddSessionInSlot(state.Session{Person: state.LocalPersonID, Name: "alpha", Gateways: []string{"telegram"}}, nil); err != nil {
		t.Fatal(err)
	}
	table := newSessionTable(newHostMessages(), nil, nil, nil)
	table.gateways = []Deps{kindedDep("telegram")}

	if table.Rebind(st, "alpha") {
		t.Fatal("Rebind reported a live session for a session that is not running")
	}
}
