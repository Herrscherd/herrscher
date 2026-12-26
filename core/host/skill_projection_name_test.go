package host

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/skilllibrary"
)

func TestSkillProjectionRootRefusesAHiddenSessionAsTheProjectionDoes(t *testing.T) {
	statePath := filepath.Join(t.TempDir(), "state.json")
	if _, err := skillProjectionRoot(statePath, ".kept"); !errors.Is(err, skilllibrary.ErrHiddenSession) {
		t.Fatalf("err = %v, want ErrHiddenSession", err)
	}
}
