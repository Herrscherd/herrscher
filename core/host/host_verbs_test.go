package host

import (
	"slices"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

func TestPluginArgvNoBuildAcceptsBothSpellings(t *testing.T) {
	cases := []struct {
		name string
		args map[string]string
		want bool
	}{
		{name: "the flag spelling", args: map[string]string{paramNoBuildFlag: "true"}, want: true},
		{name: "the parameter spelling", args: map[string]string{paramNoBuild: "true"}, want: true},
		{name: "neither spelling", args: make(map[string]string), want: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			argv, err := pluginArgv(contracts.Input{Args: tc.args, Rest: []string{"example.test/acme/beta"}}, verbAdd)
			if err != nil {
				t.Fatal(err)
			}
			if got := slices.Contains(argv, flagNoBuild); got != tc.want {
				t.Fatalf("argv %v carries %s = %v, want %v", argv, flagNoBuild, got, tc.want)
			}
		})
	}
}
