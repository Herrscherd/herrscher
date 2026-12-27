package terminalcmd

import (
	"slices"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

func TestPluginArgvNoBuildIsAParameter(t *testing.T) {
	cases := []struct {
		name string
		args map[string]string
		want bool
	}{
		{name: "the parameter", args: map[string]string{NoBuildParam: "true"}, want: true},
		{name: "absent", args: make(map[string]string), want: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			argv, err := pluginArgv(contracts.Input{Args: tc.args, Rest: []string{"example.test/acme/beta"}}, VerbAdd)
			if err != nil {
				t.Fatal(err)
			}
			if got := slices.Contains(argv, flagNoBuild); got != tc.want {
				t.Fatalf("argv %v carries %s = %v, want %v", argv, flagNoBuild, got, tc.want)
			}
		})
	}
}
