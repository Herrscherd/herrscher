// Package localname checks that a name is local to the os.Root it is taken from, so every public entry that receives one
// refuses an absolute name or one that leaves its root in the same typed way.
package localname

import (
	"errors"
	"fmt"
	"path/filepath"
)

// ErrNotLocal reports a name that is absolute or leaves the root it is taken from.
var ErrNotLocal = errors.New("the name is not local to its root")

// Check returns an error wrapping ErrNotLocal when name is not local, and nil otherwise.
func Check(name string) error {
	if filepath.IsLocal(name) {
		return nil
	}
	return fmt.Errorf("%q: %w", name, ErrNotLocal)
}
