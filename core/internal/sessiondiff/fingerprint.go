package sessiondiff

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const maxFingerprintBytes = 8 << 20

func eligibleForFingerprint(dir string, file File) bool {
	if file.Status == StatusDeleted || file.Truncated {
		return false
	}
	info, err := os.Lstat(filepath.Join(dir, file.Path))
	if err != nil {
		return false
	}
	return info.Mode().IsRegular() && info.Size() <= maxFingerprintBytes
}

func hashFiles(ctx context.Context, dir string, files []File) ([]string, error) {
	hashes := make([]string, len(files))
	eligible := make([]int, 0, len(files))
	for idx := range files {
		if eligibleForFingerprint(dir, files[idx]) {
			eligible = append(eligible, idx)
		}
	}
	if len(eligible) == 0 {
		return hashes, nil
	}
	batch, err := hashIndexes(ctx, dir, files, eligible)
	if err == nil {
		for pos, idx := range eligible {
			hashes[idx] = batch[pos]
		}
		return hashes, nil
	}
	if ctxErr := ctx.Err(); ctxErr != nil {
		return nil, ctxErr
	}
	for _, idx := range eligible {
		if one, oneErr := hashIndexes(ctx, dir, files, []int{idx}); oneErr == nil {
			hashes[idx] = one[0]
		}
	}
	return hashes, nil
}

func hashIndexes(ctx context.Context, dir string, files []File, indexes []int) ([]string, error) {
	args := []string{"hash-object", "--"}
	for _, idx := range indexes {
		args = append(args, files[idx].Path)
	}
	out, err := gitOutput(ctx, dir, args...)
	if err != nil {
		return nil, err
	}
	hashes := strings.Split(out, "\n")
	if len(hashes) != len(indexes) {
		return nil, fmt.Errorf("%w: %d fingerprints for %d files", ErrDiffShape, len(hashes), len(indexes))
	}
	return hashes, nil
}

func keepStableFingerprints(files []File, before, after []string) {
	for idx := range files {
		if before[idx] != "" && before[idx] == after[idx] {
			files[idx].Fingerprint = after[idx]
		}
	}
}

func untrackedStubs(dir string, paths []string, bound int64) []File {
	stubs := make([]File, 0, len(paths))
	for _, path := range paths {
		stub := File{Path: path, Status: StatusAdded}
		if info, err := os.Lstat(filepath.Join(dir, path)); err == nil && info.Size() > bound {
			stub.Truncated = true
		}
		stubs = append(stubs, stub)
	}
	return stubs
}
