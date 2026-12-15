package sessiondiff

import (
	"context"
	"fmt"
	"strings"
)

func fingerprintFiles(ctx context.Context, dir string, files []File) error {
	present := make([]int, 0, len(files))
	for idx := range files {
		if files[idx].Status != StatusDeleted && !files[idx].Truncated {
			present = append(present, idx)
		}
	}
	if len(present) == 0 {
		return nil
	}
	args := []string{"hash-object", "--"}
	for _, idx := range present {
		args = append(args, files[idx].Path)
	}
	out, err := gitOutput(ctx, dir, args...)
	if err != nil {
		return err
	}
	hashes := strings.Split(out, "\n")
	if len(hashes) != len(present) {
		return fmt.Errorf("%w: %d fingerprints for %d files", ErrDiffShape, len(hashes), len(present))
	}
	for pos, idx := range present {
		files[idx].Fingerprint = hashes[pos]
	}
	return nil
}
