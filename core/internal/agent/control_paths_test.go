package agent

import (
	"slices"
	"testing"
)

func TestControlPathsCoverGitAndEveryMaterializedFile(t *testing.T) {
	got := ControlPaths()
	for _, want := range []string{gitDir, footprintDir, fixtureFile} {
		if !slices.Contains(got, want) {
			t.Errorf("ControlPaths() = %v, lacks %q", got, want)
		}
	}
}
