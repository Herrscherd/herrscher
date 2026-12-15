package host

import (
	"context"
	"io"
	"slices"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/supervisor"
)

var accessExemptVerbs = map[string]string{}

var accessGovernedNamespaces = []string{"session", "checkpoint", "account"}

func TestEveryGovernedVerbDeclaresItsAccess(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	st := state.NewState(t.TempDir() + "/s.json")
	sup := supervisor.NewSupervisor(ctx, "/nonexistent/herrscher", testRuntime(t), nil)
	reg, _, err := buildRegistry(ctx, Deps{}, Options{Runtime: testRuntime(t), StatePath: t.TempDir() + "/s.json", DefaultCmd: "banyan", Language: i18n.English}, st, sup, "", nil, newApprovalTable(io.Discard), newSessionTable(newHostMessages(), clitext.NewMessages(), nil, nil))
	if err != nil {
		t.Fatal(err)
	}
	governed := 0
	for _, cmd := range reg.Commands() {
		if !slices.Contains(accessGovernedNamespaces, cmd.Path[0]) {
			continue
		}
		governed++
		verb := strings.Join(cmd.Path, " ")
		if _, exempt := accessExemptVerbs[verb]; exempt {
			continue
		}
		if !cmd.ReadOnly && !cmd.Access.Valid() {
			t.Errorf("%q declares neither Reads() nor a valid Access: the level check never applies to it", verb)
		}
	}
	if governed == 0 {
		t.Fatal("the registry holds no session verb to govern")
	}
}
