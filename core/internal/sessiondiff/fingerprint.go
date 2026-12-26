package sessiondiff

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const (
	maxFingerprintBytes = 8 << 20
	indexHeaderPrefix   = "index "
	patchHunkPrefix     = "@@"
	objectIDSHA1        = 40
	objectIDSHA256      = 64
	hexDigits           = "0123456789abcdef"
)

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

func assignCommitFingerprints(files []File) {
	for idx := range files {
		if files[idx].Status != StatusDeleted && !files[idx].Truncated {
			files[idx].Fingerprint = patchObjectID(files[idx].Patch)
		}
	}
}

func assignTrackedFingerprints(dir string, files []File) {
	for idx := range files {
		if eligibleForFingerprint(dir, files[idx]) {
			files[idx].Fingerprint = patchObjectID(files[idx].Patch)
		}
	}
}

func assignUntrackedFingerprints(ctx context.Context, dir string, files []File) error {
	candidates := make([]int, 0, len(files))
	for idx := range files {
		if eligibleForFingerprint(dir, files[idx]) && patchObjectID(files[idx].Patch) != "" {
			candidates = append(candidates, idx)
		}
	}
	if len(candidates) == 0 {
		return nil
	}
	args := []string{"hash-object", "--"}
	for _, idx := range candidates {
		args = append(args, files[idx].Path)
	}
	out, err := gitOutput(ctx, dir, args...)
	if err != nil {
		return err
	}
	hashes := strings.Split(out, "\n")
	if len(hashes) != len(candidates) {
		return fmt.Errorf("%w: %d fingerprints for %d files", ErrDiffShape, len(hashes), len(candidates))
	}
	for pos, idx := range candidates {
		if hashes[pos] == patchObjectID(files[idx].Patch) {
			files[idx].Fingerprint = hashes[pos]
		}
	}
	return nil
}

func patchObjectID(patch string) string {
	for _, line := range strings.Split(patch, "\n") {
		if strings.HasPrefix(line, patchHunkPrefix) {
			return ""
		}
		if !strings.HasPrefix(line, indexHeaderPrefix) {
			continue
		}
		fields := strings.Fields(strings.TrimPrefix(line, indexHeaderPrefix))
		if len(fields) == 0 {
			return ""
		}
		parts := strings.Split(fields[0], "..")
		if len(parts) != 2 || !isObjectID(parts[1]) || strings.Trim(parts[1], "0") == "" {
			return ""
		}
		return parts[1]
	}
	return ""
}

func isObjectID(objectName string) bool {
	if len(objectName) != objectIDSHA1 && len(objectName) != objectIDSHA256 {
		return false
	}
	return strings.Trim(objectName, hexDigits) == ""
}
