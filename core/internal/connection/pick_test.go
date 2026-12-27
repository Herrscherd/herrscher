package connection_test

import (
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/connection"
)

func TestAnAccessAnswerIsParsedOnlyWithItsPrefixAndAKnownWord(t *testing.T) {
	id, answer, ok := connection.ParsePick("herrscher-access:req1:always")
	if !ok || id != "req1" || answer != connection.AnswerAlways {
		t.Fatalf("parse = (%q, %v, %v), want (req1, always, true)", id, answer, ok)
	}
	for _, value := range []string{"req1:always", "herrscher-access:req1", "herrscher-access:req1:maybe"} {
		if _, _, ok := connection.ParsePick(value); ok {
			t.Fatalf("ParsePick(%q) accepted", value)
		}
	}
}

func TestEveryChoiceOfAnAccessQuestionParsesBackToItsAnswer(t *testing.T) {
	choices := connection.Choices("req1")
	answers := connection.Answers()
	if len(choices) != len(answers) {
		t.Fatalf("choices = %d, want %d", len(choices), len(answers))
	}
	for i, choice := range choices {
		if id, answer, ok := connection.ParsePick(choice.Value); !ok || id != "req1" || answer != answers[i] {
			t.Fatalf("choice %q parses to (%q, %v, %v), want (req1, %v, true)", choice.Value, id, answer, ok, answers[i])
		}
	}
}
