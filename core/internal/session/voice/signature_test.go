package voice

import (
	"sync"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

func forged() contracts.Event {
	return contracts.Event{TurnID: "forged", Agent: "forged", SessionIncarnation: "forged", Body: contracts.InputEvent{Turn: &contracts.TurnContext{}}}
}

func turnOf(event contracts.Event) *contracts.TurnContext {
	input, isInput := event.Body.(contracts.InputEvent)
	if !isInput {
		return nil
	}
	return input.Turn
}

func requireSigned(t *testing.T, got contracts.Event, turnID, agent string) {
	t.Helper()
	if got.SessionIncarnation != "run-1" || got.TurnID != turnID || got.Agent != agent {
		t.Fatalf("signed run %q, turn %q, agent %q, want run-1, %q, %q", got.SessionIncarnation, got.TurnID, got.Agent, turnID, agent)
	}
}

func TestSignReplacesTheMarksOfAnEvent(t *testing.T) {
	signature := NewSignature("run-1", "agent-1")
	requireSigned(t, signature.Sign(forged()), "", "")

	signature.Open(testTurn)
	requireSigned(t, signature.Sign(forged()), testTurn, "agent-1")

	signature.Pick("pick-1")
	requireSigned(t, signature.Sign(forged()), "pick-1", "")

	signature.Clear()
	requireSigned(t, signature.Sign(forged()), "", "")
}

func TestRenameAgentSignsWhatFollowsWithTheNewName(t *testing.T) {
	signature := NewSignature("run-1", "agent-1")
	signature.RenameAgent("agent-1", "agent-2")
	signature.Open(testTurn)
	requireSigned(t, signature.Sign(forged()), testTurn, "agent-2")
}

func TestRenameAgentLeavesAnotherAgentsSignatureAlone(t *testing.T) {
	signature := NewSignature("run-1", "agent-1")
	signature.RenameAgent("agent-9", "agent-2")
	signature.Open(testTurn)
	requireSigned(t, signature.Sign(forged()), testTurn, "agent-1")
}

func TestOwnKeepsTheTurnThatAnEventNames(t *testing.T) {
	signature := NewSignature("run-1", "agent-1")
	signature.Open(testTurn)
	event := forged()
	event.TurnID = "waiting"
	if got := signature.Own(event); got.TurnID != "waiting" || got.SessionIncarnation != "run-1" {
		t.Fatalf("own = %+v, want the turn kept and the run replaced", got)
	}
}

func TestStampDropsTheContextOfTheTurn(t *testing.T) {
	signature := NewSignature("run-1", "agent-1")
	if turnOf(signature.Sign(forged())) == nil {
		t.Fatal("sign dropped the context that the agent needs")
	}
	if turnOf(signature.Stamp(forged())) != nil {
		t.Fatal("stamp kept the context of the turn")
	}
}

func TestASignatureNeverMixesATurnAndAChoice(t *testing.T) {
	signature := NewSignature("run-1", "agent-1")
	var group sync.WaitGroup
	group.Go(func() {
		for range 200 {
			signature.Open(testTurn)
			signature.Pick("pick-1")
		}
	})
	for range 200 {
		if got := signature.Sign(forged()); (got.TurnID == testTurn) != (got.Agent == "agent-1") {
			t.Errorf("signed turn %q with agent %q", got.TurnID, got.Agent)
		}
	}
	group.Wait()
}
