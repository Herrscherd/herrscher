package manager

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/internal/agent"
)

type unreadableSoul struct {
	agentStore

	broken string
}

func (u unreadableSoul) Soul(name string) (string, error) {
	if name == u.broken {
		return "", errors.New("soul file is a directory")
	}
	return u.agentStore.Soul(name)
}

func TestAgentListJSONKeepsTheOtherAgentsWhenOneSoulCannotBeRead(t *testing.T) {
	h, _, _, _, _, _ := newTestHandler(t, "category")
	for _, name := range []string{"alpha", "beta"} {
		if _, err := h.agents.Create(agent.CreateSpec{Name: name}); err != nil {
			t.Fatal(err)
		}
	}
	h.agents = unreadableSoul{agentStore: h.agents, broken: "beta"}

	out, err := cli.Plain(h.agentListRun(context.Background(), contracts.Input{JSON: true}))
	if err != nil {
		t.Fatalf("agent list must not fail for one unreadable soul: %v", err)
	}
	var rows []map[string]any
	if err := json.Unmarshal([]byte(out), &rows); err != nil {
		t.Fatalf("not JSON: %v (%q)", err, out)
	}
	byName := make(map[string]map[string]any)
	for _, row := range rows {
		name, ok := row["name"].(string)
		if !ok {
			t.Fatalf("row without a string name: %v", row)
		}
		byName[name] = row
	}
	if len(byName) != 2 {
		t.Fatalf("agent list = %v, want both agents", byName)
	}
	if _, flagged := byName["alpha"]["soul_error"]; flagged {
		t.Fatalf("alpha has a readable soul, got row %v", byName["alpha"])
	}
	reason, ok := byName["beta"]["soul_error"].(string)
	if !ok || reason != "soul file is a directory" {
		t.Fatalf("beta must report its unreadable soul, got row %v", byName["beta"])
	}
}
