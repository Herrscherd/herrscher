package localname

import (
	"errors"
	"testing"
)

func TestCheckAcceptsNamesInsideTheRoot(t *testing.T) {
	for _, name := range []string{"vault.json", ".lock", "dir/file"} {
		if err := Check(name); err != nil {
			t.Errorf("Check(%q) = %v, want nil", name, err)
		}
	}
}

func TestCheckRefusesAbsoluteAndEscapingNames(t *testing.T) {
	for _, name := range []string{"/etc/passwd", "../outside", "dir/../../outside", ""} {
		if err := Check(name); !errors.Is(err, ErrNotLocal) {
			t.Errorf("Check(%q) = %v, want ErrNotLocal", name, err)
		}
	}
}
