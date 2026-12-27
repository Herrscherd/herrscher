package connection

import (
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

const pickPrefix = "herrscher-access:"

// IsPick reports whether value was offered as an answer to a connection question.
func IsPick(value string) bool {
	return strings.HasPrefix(value, pickPrefix)
}

// Choices are the answers offered for a question.
func Choices(questionID string) []contracts.Choice {
	answers := Answers()
	choices := make([]contracts.Choice, 0, len(answers))
	for _, answer := range answers {
		choices = append(choices, contracts.Choice{Label: answer.String(), Value: pickPrefix + questionID + ":" + answer.String()})
	}
	return choices
}

// ParsePick reads the question a chosen value answers, and the answer it gives.
func ParsePick(value string) (string, Answer, bool) {
	rest, prefixed := strings.CutPrefix(value, pickPrefix)
	questionID, word, ok := strings.Cut(rest, ":")
	if !prefixed || !ok {
		return "", 0, false
	}
	answer, known := AnswerNamed(word)
	return questionID, answer, known
}
