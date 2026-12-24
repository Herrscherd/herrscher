package forge

import (
	"errors"
	"testing"
)

func TestAgentReviewStateRefusesAnyWordOutsideTheFour(t *testing.T) {
	var state AgentReviewState
	if err := state.UnmarshalText([]byte("stuck")); !errors.Is(err, ErrAgentReviewState) {
		t.Fatalf("UnmarshalText(stuck) = %v, want ErrAgentReviewState", err)
	}
	if _, err := AgentReviewState(0).MarshalText(); !errors.Is(err, ErrAgentReviewState) {
		t.Fatalf("MarshalText(zero state) = %v, want ErrAgentReviewState", err)
	}
	for _, word := range []string{"running", "approved", "changes", "failed"} {
		var parsed AgentReviewState
		if err := parsed.UnmarshalText([]byte(word)); err != nil {
			t.Fatal(err)
		}
		back, err := parsed.MarshalText()
		if err != nil {
			t.Fatal(err)
		}
		if string(back) != word {
			t.Fatalf("state %q round-trips to %q", word, back)
		}
	}
}
