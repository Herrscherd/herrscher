package modelcatalog

import "testing"

func TestReplaceEffortSetsTheLevelOnACommandWithoutOne(t *testing.T) {
	if got := ReplaceEffort("banyan --model x", "high"); got != "banyan --model x --effort high" {
		t.Fatalf("ReplaceEffort = %q", got)
	}
}

func TestReplaceEffortDropsEveryLevelItReplaces(t *testing.T) {
	cases := map[string]string{
		"banyan --effort low":       "banyan --effort max",
		"banyan --effort=low":       "banyan --effort max",
		"banyan --effort low --x 1": "banyan --x 1 --effort max",
		"banyan --effort=low --x 1": "banyan --x 1 --effort max",
	}
	for command, want := range cases {
		if got := ReplaceEffort(command, "max"); got != want {
			t.Fatalf("ReplaceEffort(%q, max) = %q, want %q", command, got, want)
		}
	}
}

func TestReplaceEffortWithoutALevelLeavesNoEffort(t *testing.T) {
	if got := ReplaceEffort("banyan --effort high --x 1", ""); got != "banyan --x 1" {
		t.Fatalf("ReplaceEffort with an empty level = %q, want the effort dropped", got)
	}
}
