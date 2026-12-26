package host

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/supervisor"
)

func TestCommandsJSONListsTheParamsOfSessionCreateAndEffort(t *testing.T) {
	sessionTab := newSessionTable(clitext.NewMessages(), nil, nil)
	approvalTab := testApprovals(t, servedTo(sessionTab))
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	st := state.NewState(t.TempDir() + "/s.json")
	sup := supervisor.NewSupervisor(ctx, "/nonexistent/herrscher", testRuntime(t), nil)
	reg, _, err := buildTestRegistry(ctx, Options{Runtime: testRuntime(t), StatePath: t.TempDir() + "/s.json", DefaultCmd: "banyan", Language: i18n.English}, st, sup, nil, approvalTab, sessionTab)
	if err != nil {
		t.Fatal(err)
	}

	out, err := dispatchText(ctx, reg, []string{"commands", "--json"})
	if err != nil {
		t.Fatalf("commands --json: %v", err)
	}
	var specs []struct {
		Path   []string `json:"path"`
		Params []struct {
			Name string `json:"name"`
		} `json:"params"`
	}
	if err := json.Unmarshal([]byte(out), &specs); err != nil {
		t.Fatalf("commands --json did not answer JSON: %v", err)
	}
	paramsOf := func(path string) []string {
		for _, spec := range specs {
			if strings.Join(spec.Path, " ") != path {
				continue
			}
			names := make([]string, 0, len(spec.Params))
			for _, param := range spec.Params {
				names = append(names, param.Name)
			}
			return names
		}
		t.Fatalf("commands --json omits %q", path)
		return nil
	}
	if got := paramsOf("session create"); !slices.Contains(got, "no-agent") {
		t.Fatalf("session create params = %v, want no-agent listed", got)
	}
	if got := paramsOf("session effort"); !slices.Contains(got, "name") || !slices.Contains(got, "effort") {
		t.Fatalf("session effort params = %v, want name and effort listed", got)
	}
}
