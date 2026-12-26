package sessiondiff

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

const (
	maxFingerprintBytes = 8 << 20
	indexHeaderPrefix   = "index "
	patchHunkPrefix     = "@@"
	objectIDSHA1        = 40
	objectIDSHA256      = 64
	hexDigits           = "0123456789abcdef"
	treeModeRegular     = "100644"
	treeModeExecutable  = "100755"
	treeTypeBlob        = "blob"
)

type committedEntry struct {
	regular bool
	size    int64
}

func fingerprintable(regular bool, size int64) bool {
	return regular && size <= maxFingerprintBytes
}

func eligibleForFingerprint(dir string, file File) bool {
	if file.Status == StatusDeleted || file.Truncated {
		return false
	}
	info, err := os.Lstat(filepath.Join(dir, file.Path))
	if err != nil {
		return false
	}
	return fingerprintable(info.Mode().IsRegular(), info.Size())
}

func assignCommitFingerprints(ctx context.Context, dir, commit string, files []File) error {
	candidates := make([]int, 0, len(files))
	for idx := range files {
		if files[idx].Status != StatusDeleted && !files[idx].Truncated && patchObjectID(files[idx].Patch) != "" {
			candidates = append(candidates, idx)
		}
	}
	if len(candidates) == 0 {
		return nil
	}
	paths := make([]string, 0, len(candidates))
	for _, idx := range candidates {
		paths = append(paths, files[idx].Path)
	}
	entries, err := committedEntries(ctx, dir, commit, paths)
	if err != nil {
		return err
	}
	for _, idx := range candidates {
		entry, found := entries[files[idx].Path]
		if found && fingerprintable(entry.regular, entry.size) {
			files[idx].Fingerprint = patchObjectID(files[idx].Patch)
		}
	}
	return nil
}

func committedEntries(ctx context.Context, dir, commit string, paths []string) (map[string]committedEntry, error) {
	out, err := gitRaw(ctx, dir, append([]string{"--literal-pathspecs", "ls-tree", "-r", "-l", "-z", commit, "--"}, paths...)...)
	if err != nil {
		return nil, err
	}
	entries := make(map[string]committedEntry, len(paths))
	for _, record := range strings.Split(out, "\x00") {
		meta, path, found := strings.Cut(record, "\t")
		fields := strings.Fields(meta)
		if !found || len(fields) != 4 {
			continue
		}
		size, err := strconv.ParseInt(fields[3], 10, 64)
		if err != nil {
			continue
		}
		mode := fields[0]
		entries[path] = committedEntry{
			regular: fields[1] == treeTypeBlob && (mode == treeModeRegular || mode == treeModeExecutable),
			size:    size,
		}
	}
	return entries, nil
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
