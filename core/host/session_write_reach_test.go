package host

import (
	"encoding/json"
	"io"
	"slices"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/protocol"
	"github.com/Herrscherd/herrscher/core/plugincmd"
)

func TestSessionWritesAreRunFromTheInterfaceAndNeverReadByIt(t *testing.T) {
	var plugins []contracts.Plugin
	for _, verb := range []string{"commit", "push", "revert"} {
		plugins = append(plugins, running("runs-"+verb, "session", verb), reading("reads-"+verb, "session", verb))
	}
	reg, _, err := buildRegistryWithConnectors(t, io.Discard, nil, plugins, plugincmd.Collected{})
	if err != nil {
		t.Fatalf("the host did not start: %v", err)
	}
	out, err := dispatchText(t.Context(), reg, []string{"ui", "contributions"})
	if err != nil {
		t.Fatal(err)
	}
	var drawn protocol.UIContributions
	if err := json.Unmarshal([]byte(out), &drawn); err != nil {
		t.Fatalf("ui contributions = %s: %v", out, err)
	}
	var kinds []string
	for index := range drawn {
		kinds = append(kinds, drawn[index].Kind)
	}
	if want := []string{"runs-commit", "runs-push", "runs-revert"}; !slices.Equal(kinds, want) {
		t.Fatalf("contributions = %v, want %v", kinds, want)
	}
}

func TestSessionForgeWritesReachTheInterface(t *testing.T) {
	reg := productionRegistry(t)
	for _, words := range [][]string{
		{"session", "pr", "ready"},
		{"session", "pr", "resolve"},
		{"session", "pr", "comment-line"},
		{"session", "pr", "approve"},
		{"session", "pr", "request-changes"},
		{"session", "pr", "merge"},
	} {
		facts, ok := reg.Index().Mounted(words)
		if !ok || !facts.Reach.All() {
			t.Fatalf("%v is not mounted for every interface: %+v", words, facts)
		}
	}
}
