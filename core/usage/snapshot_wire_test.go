package usage

import (
	"encoding/json"
	"testing"
)

func TestSnapshotWireCarriesProjectCountOnlyWhenPositive(t *testing.T) {
	snapshot := Snapshot{Range: Range24h, Limits: []AccountLimits{
		{Vendor: "claude", Account: "work", Status: LimitsReady, ProjectCount: 3},
		{Vendor: "claude", Account: "home", Status: LimitsReady},
	}}
	raw, err := json.Marshal(toWire(snapshot))
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var decoded struct {
		Limits []map[string]json.RawMessage `json:"limits"`
	}
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if len(decoded.Limits) != 2 {
		t.Fatalf("limits = %d entries, want 2: %s", len(decoded.Limits), raw)
	}
	if got := string(decoded.Limits[0]["projectCount"]); got != "3" {
		t.Fatalf("projectCount = %q, want 3: %s", got, raw)
	}
	if _, ok := decoded.Limits[1]["projectCount"]; ok {
		t.Fatalf("projectCount present at zero, want omitted: %s", raw)
	}
}

func TestSnapshotWireRoundTripKeepsProjectCount(t *testing.T) {
	snapshot := Snapshot{Range: Range24h, Limits: []AccountLimits{
		{Vendor: "claude", Account: "work", Status: LimitsReady, ProjectCount: 3},
		{Vendor: "claude", Account: "home", Status: LimitsReady},
	}}
	raw, err := json.Marshal(toWire(snapshot))
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var wire snapshotWire
	if err := json.Unmarshal(raw, &wire); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	got := fromWire(wire).Limits
	if len(got) != 2 || got[0].ProjectCount != 3 || got[1].ProjectCount != 0 {
		t.Fatalf("round trip ProjectCount = %+v, want 3 then 0", got)
	}
}
