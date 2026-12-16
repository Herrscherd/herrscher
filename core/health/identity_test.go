package health

import (
	"encoding/json"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

func TestCheckIdentityRoundTripsThroughTheWire(t *testing.T) {
	snapshot := Snapshot{Checks: []Check{
		{Group: GroupGateways, Name: "gateway-one", DisplayName: "Gateway One", Logo: "gateway-one", Report: contracts.ProbeReport{State: contracts.HealthOK}},
		{Group: GroupBackends, Name: "backend-one", Report: contracts.ProbeReport{State: contracts.HealthOK}},
	}}
	raw, err := Encode(snapshot)
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := Decode(raw)
	if err != nil {
		t.Fatal(err)
	}
	if got := decoded.Checks[0]; got.DisplayName != "Gateway One" || got.Logo != "gateway-one" {
		t.Fatalf("identity = %q/%q after the wire, want Gateway One/gateway-one", got.DisplayName, got.Logo)
	}
	if got := decoded.Checks[1]; got.DisplayName != "" || got.Logo != "" {
		t.Fatalf("undeclared identity = %q/%q, want empty", got.DisplayName, got.Logo)
	}
}

func TestUndeclaredIdentityLeavesNoFieldOnTheWire(t *testing.T) {
	raw, err := Encode(Snapshot{Checks: []Check{{Group: GroupBackends, Name: "backend-one", Report: contracts.ProbeReport{State: contracts.HealthOK}}}})
	if err != nil {
		t.Fatal(err)
	}
	var wire struct {
		Checks []map[string]any `json:"checks"`
	}
	if err := json.Unmarshal(raw, &wire); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"display_name", "logo"} {
		if _, present := wire.Checks[0][key]; present {
			t.Fatalf("wire carries %s for an undeclared identity: %s", key, strings.TrimSpace(string(raw)))
		}
	}
}
