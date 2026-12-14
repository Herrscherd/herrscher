package cli

import (
	"errors"
	"slices"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
)

func TestTreeGivesEachLeafItsDerivedValues(t *testing.T) {
	reg := NewRegistry(clitext.NewMessages())
	for _, cmd := range []contracts.Cmd{
		contracts.New("session", "list").Do(noopRun),
		contracts.New("role", "map", "add").Do(noopRun),
		contracts.New("session", "pr", "open").Do(noopRun),
	} {
		if err := reg.Add(cmd); err != nil {
			t.Fatalf("Add(%v): %v", cmd.Path, err)
		}
	}
	leaves, err := reg.Tree()
	if err != nil {
		t.Fatalf("Tree: %v", err)
	}
	got := make(map[string]contracts.Leaf, len(leaves))
	for _, leaf := range leaves {
		got[strings.Join(leaf.Path(), " ")] = leaf
	}
	if len(got) != 3 {
		t.Fatalf("Tree has %d leaves, want 3", len(got))
	}
	if leaf := got["role map add"]; leaf.Role() != contracts.Operator || leaf.Agents() != contracts.AgentsNever {
		t.Fatalf("role map add = (%v, %v), want (operator, never)", leaf.Role(), leaf.Agents())
	}
	if leaf := got["session pr open"]; !slices.Equal(leaf.Path(), []string{"session", "pr", "open"}) || leaf.Role() != contracts.Member {
		t.Fatalf("session pr open = %v, %v, want member under session pr", leaf.Path(), leaf.Role())
	}
}

func TestAddRefusesAPathThatIsBothACommandAndAPrefix(t *testing.T) {
	reg := NewRegistry(clitext.NewMessages())
	if err := reg.Add(contracts.New("session", "list").Do(noopRun)); err != nil {
		t.Fatalf("Add(session list): %v", err)
	}
	err := reg.Add(contracts.New("session", "list", "more").Do(noopRun))
	var node *contracts.NodeError
	if !errors.As(err, &node) || !errors.Is(err, contracts.ErrDuplicatePath) {
		t.Fatalf("Add(session list more) err = %v, want a NodeError wrapping ErrDuplicatePath", err)
	}
	if got := len(reg.Commands()); got != 1 {
		t.Fatalf("a refused command was registered: %d commands", got)
	}
}

func TestAddRefusesACommandDeeperThanASubcommand(t *testing.T) {
	reg := NewRegistry(clitext.NewMessages())
	err := reg.Add(contracts.New("a", "b", "c", "d").Do(noopRun))
	if !errors.Is(err, contracts.ErrDepth) {
		t.Fatalf("Add(a b c d) err = %v, want ErrDepth", err)
	}
}
