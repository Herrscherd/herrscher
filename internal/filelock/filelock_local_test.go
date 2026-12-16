package filelock

import (
	"errors"
	"testing"

	"github.com/Herrscherd/herrscher/internal/localname"
)

func TestEveryEntryRefusesANameThatIsNotLocalToItsRoot(t *testing.T) {
	_, root := lockDirRoot(t)
	for _, name := range []string{"/abs.lock", "../escape.lock"} {
		if _, err := AcquireIn(t.Context(), root, name); !errors.Is(err, localname.ErrNotLocal) {
			t.Errorf("AcquireIn(%q) = %v, want ErrNotLocal", name, err)
		}
		if _, err := AcquireSharedIn(t.Context(), root, name); !errors.Is(err, localname.ErrNotLocal) {
			t.Errorf("AcquireSharedIn(%q) = %v, want ErrNotLocal", name, err)
		}
		if _, _, err := TryAcquireAndRemoveIn(root, name); !errors.Is(err, localname.ErrNotLocal) {
			t.Errorf("TryAcquireAndRemoveIn(%q) = %v, want ErrNotLocal", name, err)
		}
		if _, err := OpenIn(root, name); !errors.Is(err, localname.ErrNotLocal) {
			t.Errorf("OpenIn(%q) = %v, want ErrNotLocal", name, err)
		}
	}
}
