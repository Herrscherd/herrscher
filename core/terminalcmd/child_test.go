package terminalcmd

import (
	"io"
	"slices"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher/core/envx"
)

func TestEachHostVerbRunsItsChildWithTheArgvItsFlagsAsk(t *testing.T) {
	const binary = "/opt/herrscher"
	cases := []struct {
		verb  childVerb
		input command.Input
		want  []string
	}{
		{setupCheckVerb(), command.Input{Args: map[string]string{ProbeParam: "true"}, JSON: true}, []string{"setup", "check", "--probe", "--json"}},
		{setupCheckVerb(), command.Input{}, []string{"setup", "check"}},
		{pluginListVerb(), command.Input{}, []string{"plugin", "list"}},
		{pluginAddVerb(), command.Input{Args: map[string]string{ModuleParam: "example.org/acme"}}, []string{"plugin", "add", "--yes", "example.org/acme"}},
		{pluginAddVerb(), command.Input{Args: map[string]string{NoBuildParam: "true"}, Rest: []string{"example.org/acme"}}, []string{"plugin", "add", "--yes", "--no-build", "example.org/acme"}},
		{pluginRemoveVerb(), command.Input{Rest: []string{"example.org/acme"}}, []string{"plugin", "remove", "--yes", "example.org/acme"}},
	}
	for _, tc := range cases {
		cmd, err := tc.verb.child(t.Context(), binary, tc.input)
		if err != nil {
			t.Fatalf("%v: %v", tc.verb.path, err)
		}
		if got := cmd.Args[1:]; !slices.Equal(got, tc.want) {
			t.Fatalf("%v ran its child with %v, want %v", tc.verb.path, got, tc.want)
		}
		if cmd.Path != binary {
			t.Fatalf("%v ran %q, want the herrscher binary", tc.verb.path, cmd.Path)
		}
	}
}

func TestAHostVerbChildNeitherInheritsTheSessionSocketNorReadsAnInput(t *testing.T) {
	t.Setenv(envx.CommandSocketVar, "/run/session.sock")
	cmd, err := pluginAddVerb().child(t.Context(), "/opt/herrscher", command.Input{Rest: []string{"example.org/acme"}})
	if err != nil {
		t.Fatal(err)
	}
	for _, pair := range cmd.Env {
		if strings.HasPrefix(pair, envx.CommandSocketVar+"=") {
			t.Fatalf("the host verb child inherits %q", pair)
		}
	}
	if cmd.Stdin == nil {
		t.Fatal("the host verb child reads the daemon's stdin")
	}
	if read, err := io.ReadAll(cmd.Stdin); err != nil || len(read) != 0 {
		t.Fatalf("the host verb child reads %q (%v), want an empty input", read, err)
	}
}
