package agenttools

import (
	"errors"
	"slices"
	"testing"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/health"
	"github.com/Herrscherd/herrscher/core/internal/agent"
)

func measuring(facts health.SelfTools) func() health.SelfTools {
	return func() health.SelfTools { return facts }
}

func listing(agents ...string) func() ([]agent.Agent, error) {
	return func() ([]agent.Agent, error) {
		var listed []agent.Agent
		for _, name := range agents {
			listed = append(listed, agent.Agent{Name: name})
		}
		return listed, nil
	}
}

func TestWithAgentsListsEveryAgentSortedAndTheSessionsWithoutOneWhileTheToolsAreOn(t *testing.T) {
	got := WithAgents(measuring(health.SelfTools{Enabled: true}), listing("beta", "alpha"))()
	if !slices.Equal(got.Agents, []string{"alpha", "beta"}) || !got.DefaultUse {
		t.Fatalf("Agents = %v, DefaultUse = %v, want the sorted agents and the default use", got.Agents, got.DefaultUse)
	}
}

func TestWithAgentsListsNoAgentWhileTheToolsAreOff(t *testing.T) {
	got := WithAgents(measuring(health.SelfTools{Enabled: false}), listing("alpha"))()
	if got.Agents != nil || got.DefaultUse {
		t.Fatalf("Agents = %v, DefaultUse = %v, want none while the tools are off", got.Agents, got.DefaultUse)
	}
}

func TestWithAgentsOmitsTheAgentsWhenTheReadFails(t *testing.T) {
	failing := func() ([]agent.Agent, error) { return nil, errors.New("unreadable") }
	got := WithAgents(measuring(health.SelfTools{Enabled: true, Tools: 2}), failing)()
	if got.Agents != nil || got.Tools != 2 || !got.DefaultUse {
		t.Fatalf("facts = %+v, want the measure kept and no agents", got)
	}
}

func TestWithAgentsKeepsTheMeasuredTokens(t *testing.T) {
	got := WithAgents(measuring(health.SelfTools{Enabled: true, Tokens: 42}), listing("alpha"))()
	if got.Tokens != 42 {
		t.Fatalf("Tokens = %d, want the measured 42", got.Tokens)
	}
}

func TestMeasuredCountsTheTokensOfTheToolsWhenTheyAreOn(t *testing.T) {
	reg := cli.NewRegistry(clitext.NewMessages())
	getenv := func(string) string { return "" }
	facts := Measured(reg, config.Config{}, getenv, newDrift(presentAsS1()))()
	if !facts.Enabled || facts.Tokens <= 0 || facts.Tokens*4 < facts.SchemaBytes {
		t.Fatalf("Tokens = %d for %d bytes, want the tokens of the declarations", facts.Tokens, facts.SchemaBytes)
	}
}
