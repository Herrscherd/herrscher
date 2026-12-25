package fleet_test

import (
	"errors"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/fleet"
)

func TestParseFullPolicyReadsTheTwoSettingsAndDefaultsToRefuse(t *testing.T) {
	cases := map[string]fleet.FullPolicy{"": fleet.FullRefuse, "refuse": fleet.FullRefuse, "wait": fleet.FullWait}
	for text, want := range cases {
		got, err := fleet.ParseFullPolicy(text)
		if err != nil || got != want {
			t.Fatalf("%q: want %q, got %q (%v)", text, want, got, err)
		}
	}
	if _, err := fleet.ParseFullPolicy("queue"); !errors.Is(err, fleet.ErrUnknownFullPolicy) {
		t.Fatalf("an unknown policy must be refused, got %v", err)
	}
}
