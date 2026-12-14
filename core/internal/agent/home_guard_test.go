package agent

import (
	"errors"
	"testing"
)

func TestHomeRefusesANameThatLeavesTheRoot(t *testing.T) {
	store := NewStore(t.TempDir())
	for _, name := range []string{"../x", "a/b", `a\b`, ".."} {
		_, err := store.home(name)
		var invalid *InvalidNameError
		if !errors.As(err, &invalid) {
			t.Fatalf("home(%q) err = %v, want InvalidNameError", name, err)
		}
	}
}
