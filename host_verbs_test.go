package main

import (
	"slices"
	"strings"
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

func TestPluginAddAndRemoveDeclareTheSameParameters(t *testing.T) {
	declared := make(map[string]contracts.Cmd)
	for _, cmd := range mustCmds(hostVerbs()) {
		declared[strings.Join(cmd.Path, " ")] = cmd
	}
	add, hasAdd := declared[familyPlugin+" "+verbAdd]
	remove, hasRemove := declared[familyPlugin+" "+verbRm]
	if !hasAdd || !hasRemove {
		t.Fatalf("plugin add declared %t, plugin rm declared %t, want both", hasAdd, hasRemove)
	}
	if !slices.Equal(add.Params, remove.Params) {
		t.Fatalf("plugin rm declares %v, plugin add declares %v, want the same parameters", remove.Params, add.Params)
	}
	if !slices.ContainsFunc(remove.Params, func(param contracts.Param) bool {
		return param.Name == paramModule && param.ValueRequired
	}) {
		t.Fatalf("plugin rm declares no %s value parameter", paramModule)
	}
}
