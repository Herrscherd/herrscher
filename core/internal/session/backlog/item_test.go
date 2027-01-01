package backlog

import (
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/internal/session/exchange"
)

func TestOnlyAPersonWroteTheMessageAnItemAnswers(t *testing.T) {
	person := Item{Event: contracts.Event{Body: contracts.InputEvent{Text: "hello"}}}
	handed := HandedOver("find the bug", "turn-1", Handoff{Exchange: exchange.Exchange{From: "lead"}})
	seeded := Seed{Task: "check", TurnID: "turn-2", From: "lead"}.item()
	if !person.FromPerson() {
		t.Fatal("a message of a person is not from a person")
	}
	if handed.FromPerson() || seeded.FromPerson() {
		t.Fatal("a task handed over or seeded is from a person")
	}
}
