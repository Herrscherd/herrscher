package healthcheck

import (
	"errors"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/plugin"
)

func TestTheEnabledFactFollowsTheConfigAndIsAbsentWhenUnknown(t *testing.T) {
	declared := plugin.Plugin{Manifest: contracts.Manifest{Kind: "cedar"}}
	unreadable := errors.New("config unreadable")
	cases := []struct {
		name    string
		needs   func(vendor string) (bool, error)
		enabled *bool
	}{
		{name: "enabled", needs: func(string) (bool, error) { return true, nil }, enabled: boolPtr(true)},
		{name: "disabled", needs: func(string) (bool, error) { return false, nil }, enabled: boolPtr(false)},
		{name: "unreadable config", needs: func(string) (bool, error) { return false, unreadable }},
		{name: "no config source", needs: nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			suite := New(Needs{BackendEnabled: tc.needs})
			got := suite.backendFacts(declared, contracts.ProbeReport{}, func(string) string { return "" })
			switch {
			case tc.enabled == nil && got.Enabled != nil:
				t.Fatalf("enabled = %v, want it absent", *got.Enabled)
			case tc.enabled != nil && (got.Enabled == nil || *got.Enabled != *tc.enabled):
				t.Fatalf("enabled = %v, want %v", got.Enabled, *tc.enabled)
			}
		})
	}
}

func boolPtr(value bool) *bool { return &value }
