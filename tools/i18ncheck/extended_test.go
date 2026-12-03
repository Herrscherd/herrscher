package main

import (
	"slices"
	"testing"
)

func TestExtendedFixtureFindsExactlyTheSentences(t *testing.T) {
	t.Parallel()
	found, err := collect("testdata/extended", []string{"manage", "core/cli", "core/host", "core/internal/manager", "plugins/terminal"})
	if err != nil {
		t.Fatal(err)
	}
	want := map[string][]string{
		"manage": {
			"Count: ",
			"Route policy was changed",
			"Session  was stopped",
			"Session stopped unexpectedly",
			"Session stopped unexpectedly",
			"The reply was cut short",
			"The session has stopped",
		},
		"core/cli":              {"cli: programmer message outside the list", "needs a value", "unknown command"},
		"core/host":             {"no session is running here"},
		"core/internal/manager": {"manager has no active lease"},
		"plugins/terminal":      {"plugin has no terminal surface"},
	}
	for key, texts := range want {
		if got := textsOf(found[key]); !slices.Equal(got, texts) {
			t.Errorf("%s: got %q, want %q", key, got, texts)
		}
	}
	for key, sentences := range found {
		if _, expected := want[key]; !expected && len(sentences) > 0 {
			t.Errorf("%s: unexpected findings %q", key, textsOf(sentences))
		}
	}
}
