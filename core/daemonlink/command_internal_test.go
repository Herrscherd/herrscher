package daemonlink

import (
	"errors"
	"testing"
)

func TestAnAnswerOfAnotherProtocolVersionIsRefused(t *testing.T) {
	for name, line := range map[string]string{
		"without a protocol field":       `{"ok":"from another daemon"}`,
		"another version's session list": `{"protocol":1,"ok":"[{\"Name\":\"lead\",\"ContextTokens\":4200}]"}`,
	} {
		if out, err := answerOf([]byte(line)); out != "" || !errors.Is(err, errProtocolMismatch) {
			t.Errorf("%s: answerOf = %q, %v, want no output and errProtocolMismatch", name, out, err)
		}
	}
}
