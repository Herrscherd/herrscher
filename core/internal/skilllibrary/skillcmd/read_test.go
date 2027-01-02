package skillcmd

import (
	"errors"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/memory"
	hostmemory "github.com/Herrscherd/herrscher/core/internal/memory"
)

const readKey = "agents/alpha/skills/deploy"

func TestSkillReadPrintsOnlyTheBodyOfALearnedSkill(t *testing.T) {
	b := newBench(t)
	b.memory = holding(learned(readKey, "Deploy the branch", nil))
	if text := b.mustRun(t, local, "read", "--key", readKey); strings.TrimSpace(text) != "corps" {
		t.Fatalf("skill read text = %q, want the body alone", text)
	}
}

func TestSkillReadJSONCarriesTheBody(t *testing.T) {
	b := newBench(t)
	b.memory = holding(learned(readKey, "Deploy the branch", nil))
	var body struct {
		Body string `json:"body"`
	}
	b.decode(t, &body, local, "read", "--key", readKey)
	if body.Body != "corps" {
		t.Fatalf("skill read body = %q, want corps", body.Body)
	}
}

func TestSkillReadReadsAnArchivedSkill(t *testing.T) {
	b := newBench(t)
	b.memory = holding(learned(readKey, "Deploy the branch", map[string]string{memory.MetaState: memory.StateArchived}))
	if text := b.mustRun(t, local, "read", "--key", readKey); strings.TrimSpace(text) != "corps" {
		t.Fatalf("skill read of an archived skill = %q, want its body", text)
	}
}

func TestSkillReadRefusesAnAbsentKey(t *testing.T) {
	b := newBench(t)
	b.memory = holding()
	_, err := b.run(t, local, "read", "--key", readKey)
	if !errors.Is(err, hostmemory.ErrNoMemory) {
		t.Fatalf("skill read of an absent key = %v, want ErrNoMemory", err)
	}
}

func TestSkillReadRefusesAMemoryThatIsNotASkill(t *testing.T) {
	b := newBench(t)
	decision := memory.Node{Key: "projects/p/decisions/region", Kind: memory.KindDecision, Body: "eu-west"}
	b.memory = holding(decision)
	_, err := b.run(t, local, "read", "--key", decision.Key)
	if err == nil || !strings.Contains(err.Error(), decision.Key) {
		t.Fatalf("skill read of a decision = %v, want a refusal naming the key", err)
	}
}
