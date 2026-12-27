package terminalcmd

import (
	"io"
	"slices"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/envx"
)

func TestEachHostVerbRunsItsChildWithTheArgvItsFlagsAsk(t *testing.T) {
	const binary = "/opt/herrscher"
	cases := []struct {
		verb  childVerb
		input contracts.Input
		want  []string
	}{
		{setupCheckVerb(), contracts.Input{Args: map[string]string{ProbeParam: "true"}, JSON: true}, []string{"setup", "check", "--probe", "--json"}},
		{setupCheckVerb(), contracts.Input{}, []string{"setup", "check"}},
		{pluginListVerb(), contracts.Input{}, []string{"plugin", "list"}},
		{pluginAddVerb(), contracts.Input{Args: map[string]string{ModuleParam: "example.org/acme"}}, []string{"plugin", "add", "--yes", "example.org/acme"}},
		{pluginAddVerb(), contracts.Input{Args: map[string]string{NoBuildParam: "true"}, Rest: []string{"example.org/acme"}}, []string{"plugin", "add", "--yes", "--no-build", "example.org/acme"}},
		{pluginRemoveVerb(), contracts.Input{Rest: []string{"example.org/acme"}}, []string{"plugin", "remove", "--yes", "example.org/acme"}},
	}
	for _, tc := range cases {
		command, err := tc.verb.child(t.Context(), binary, tc.input)
		if err != nil {
			t.Fatalf("%v: %v", tc.verb.path, err)
		}
		if got := command.Args[1:]; !slices.Equal(got, tc.want) {
			t.Fatalf("%v ran its child with %v, want %v", tc.verb.path, got, tc.want)
		}
		if command.Path != binary {
			t.Fatalf("%v ran %q, want the herrscher binary", tc.verb.path, command.Path)
		}
	}
}

func TestAHostVerbChildNeitherInheritsTheSessionSocketNorReadsAnInput(t *testing.T) {
	t.Setenv(envx.CommandSocketVar, "/run/session.sock")
	command, err := pluginAddVerb().child(t.Context(), "/opt/herrscher", contracts.Input{Rest: []string{"example.org/acme"}})
	if err != nil {
		t.Fatal(err)
	}
	for _, pair := range command.Env {
		if strings.HasPrefix(pair, envx.CommandSocketVar+"=") {
			t.Fatalf("the host verb child inherits %q", pair)
		}
	}
	if command.Stdin == nil {
		t.Fatal("the host verb child reads the daemon's stdin")
	}
	if read, err := io.ReadAll(command.Stdin); err != nil || len(read) != 0 {
		t.Fatalf("the host verb child reads %q (%v), want an empty input", read, err)
	}
}
