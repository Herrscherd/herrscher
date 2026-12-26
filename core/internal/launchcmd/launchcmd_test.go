package launchcmd

import "testing"

func TestWithEffortSetsTheLevelOnACommandWithoutOne(t *testing.T) {
	if got := WithEffort("banyan --model x", "high"); got != "banyan --model x --effort high" {
		t.Fatalf("WithEffort = %q", got)
	}
}

func TestWithEffortDropsEveryLevelItReplaces(t *testing.T) {
	cases := map[string]string{
		"banyan --effort low":       "banyan --effort max",
		"banyan --effort=low":       "banyan --effort max",
		"banyan --effort low --x 1": "banyan --x 1 --effort max",
		"banyan --effort=low --x 1": "banyan --x 1 --effort max",
	}
	for command, want := range cases {
		if got := WithEffort(command, "max"); got != want {
			t.Fatalf("WithEffort(%q, max) = %q, want %q", command, got, want)
		}
	}
}

func TestWithEffortWithoutALevelLeavesNoEffort(t *testing.T) {
	if got := WithEffort("banyan --effort high --x 1", ""); got != "banyan --x 1" {
		t.Fatalf("WithEffort with an empty level = %q, want the effort dropped", got)
	}
}

func TestALaunchCommandNamesItsModelAndItsEffort(t *testing.T) {
	cases := map[string]struct{ model, effort string }{
		"tool --model a-1 --effort high": {"a-1", "high"},
		"tool --model=a-1 --effort=low":  {"a-1", "low"},
		"tool --model":                   {},
		"tool":                           {},
	}
	for command, want := range cases {
		if model, effort := Model(command), Effort(command); model != want.model || effort != want.effort {
			t.Fatalf("%q names %q and %q, want %+v", command, model, effort, want)
		}
	}
}
