package state

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestEveryPauseReasonSurvivesTheStateFile(t *testing.T) {
	for _, reason := range PauseReasons() {
		data, err := json.Marshal(Session{Name: "s", PausedReason: reason})
		if err != nil {
			t.Fatalf("marshal %v: %v", reason, err)
		}
		var back Session
		if err := json.Unmarshal(data, &back); err != nil {
			t.Fatalf("unmarshal %v: %v", reason, err)
		}
		if back.PausedReason != reason {
			t.Fatalf("round trip of %v = %v", reason, back.PausedReason)
		}
	}
}

func TestEveryPauseReasonHasItsOwnText(t *testing.T) {
	seen := make(map[string]PauseReason)
	for reason := PausedCost; reason < pauseReasonEnd; reason++ {
		text := reason.String()
		if text == "" || strings.HasPrefix(text, "pause(") {
			t.Fatalf("%d has no text of its own: %q", reason, text)
		}
		if other, dup := seen[text]; dup {
			t.Fatalf("%q is the text of both %d and %d", text, other, reason)
		}
		seen[text] = reason
	}
	if len(seen) != len(PauseReasons()) {
		t.Fatalf("%d reasons declared, %d listed by PauseReasons", len(seen), len(PauseReasons()))
	}
}

func TestParsePauseReasonRefusesUnknownText(t *testing.T) {
	if _, err := ParsePauseReason("budget"); err == nil {
		t.Fatal("unknown text parsed as a pause reason")
	}
	if reason, err := ParsePauseReason(""); err != nil || reason != 0 {
		t.Fatalf("empty text = %v, %v; want the zero reason", reason, err)
	}
}
