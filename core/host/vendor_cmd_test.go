package host

import (
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

func TestVendorOfCmdReadsTheBinaryBehindEnvAndQuotes(t *testing.T) {
	plugins := []contracts.Plugin{testBackendPlugin("banyan")}
	cases := map[string]string{
		"banyan --model x":             "banyan",
		"/usr/bin/banyan":              "banyan",
		"env HERRSCHER_X=1 banyan --x": "banyan",
		"env A=1 B=2 /opt/bin/banyan":  "banyan",
		"FOO=1 banyan --x":             "banyan",
		"env -i banyan":                "banyan",
		"env -u HOME banyan":           "banyan",
		"env -C /tmp banyan":           "banyan",
		"env -- banyan":                "banyan",
		"env -i FOO=1 -u HOME banyan":  "banyan",
		`"/opt/my tools/banyan" --x`:   "banyan",
		`'/opt/my tools/banyan' --x`:   "banyan",
		"cedar --x":                    "",
		"env":                          "",
		"":                             "",
	}
	for cmd, want := range cases {
		if got := vendorOfCmd(cmd, plugins); got != want {
			t.Errorf("vendorOfCmd(%q) = %q, want %q", cmd, got, want)
		}
	}
}
