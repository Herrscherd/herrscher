package sessiongit

import (
	"context"
	"encoding/hex"
	"errors"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/Herrscherd/herrscher/core/internal/checkout"
	"github.com/Herrscherd/herrscher/core/internal/obs"
)

const (
	fingerprintSHA1   = 40
	fingerprintSHA256 = 64
	modeRegular       = "100644"
	modeExecutable    = "100755"
	modeSymlink       = "120000"
	modeSubmodule     = "160000"
	treeFields        = 3
)

var (
	// ErrRevertPath reports a path that is not a file inside the checkout.
	ErrRevertPath = errors.New("the path is not a file of the checkout")
	// ErrRevertGitDir reports a path inside the folder git keeps for itself.
	ErrRevertGitDir = errors.New("the path is inside the git folder")
	// ErrRevertBadHash reports a fingerprint git could not have made.
	ErrRevertBadHash = errors.New("the fingerprint is not a git hash")
	// ErrRevertAbsent reports a path that holds no file.
	ErrRevertAbsent = errors.New("there is no file at this path")
	// ErrRevertSymlink reports a path that goes through a symbolic link.
	ErrRevertSymlink = errors.New("the path goes through a symbolic link")
	// ErrRevertSubmodule reports a path that is a submodule.
	ErrRevertSubmodule = errors.New("the path is a submodule")
	// ErrRevertUntracked reports a file the last commit does not have.
	ErrRevertUntracked = errors.New("the file is not in the last commit")
	// ErrRevertStale reports a file that changed since its fingerprint was read.
	ErrRevertStale = errors.New("the file changed since it was read")
	// ErrRevertFailed reports a revert that could not be done and left the file as it was.
	ErrRevertFailed = errors.New("the revert failed")
	// ErrRevertUnstaged reports a file that was reverted while its staged change was not.
	ErrRevertUnstaged = errors.New("the file is reverted but its staged change is not")
	// ErrRevertUnsupportedMode reports an entry of the last commit that is neither a file nor a link.
	ErrRevertUnsupportedMode = errors.New("the last commit holds an unsupported kind of entry")
	// ErrRevertMalformedTree reports a listing of the last commit that could not be read.
	ErrRevertMalformedTree = errors.New("the last commit could not be listed")
	// ErrRevertKept reports a file written during the revert, of which one content was kept beside it.
	ErrRevertKept = errors.New("the file changed during the revert and a copy was kept")
	// ErrRevertRestoreFailed reports a file that changed during the revert and could not be put back.
	ErrRevertRestoreFailed = errors.New("the previous file could not be put back")
	// ErrRevertLateWrite reports a file written right after the revert, whose previous content was kept beside it.
	ErrRevertLateWrite = errors.New("the file was written right after the revert")
)

// KeptError reports a revert stopped by Reason that left a file named Temp at the top of the checkout, so that no content is lost.
type KeptError struct {
	Temp   string
	Reason error
	Cause  error
}

// Error implements error.
func (e *KeptError) Error() string { return e.Reason.Error() }

// Unwrap returns what stopped the revert and its cause.
func (e *KeptError) Unwrap() []error { return []error{e.Reason, e.Cause} }

// Revert brings the file at rawPath of the checkout of session back to its last commit, only when its content still has
// the fingerprint rawHash, and returns its cleaned path.
func Revert(ctx context.Context, session Session, rawPath, rawHash string) (string, error) {
	return revert(ctx, session, rawPath, rawHash, revertSeams{})
}

func revert(ctx context.Context, session Session, rawPath, rawHash string, seams revertSeams) (string, error) {
	if err := session.Present(); err != nil {
		return "", err
	}
	clean, err := revertPath(rawPath)
	if err != nil {
		return "", err
	}
	fingerprint, err := parseFingerprint(rawHash)
	if err != nil {
		return "", err
	}
	mode, blob, err := headEntry(ctx, session.Dir, clean)
	if err != nil {
		return "", failure(ErrRevertFailed, err)
	}
	if mode == "" {
		return "", ErrRevertUntracked
	}
	if mode == modeSubmodule {
		return "", ErrRevertSubmodule
	}
	if linkErr := refuseLinkedPath(session.Dir, clean); linkErr != nil {
		return "", linkErr
	}
	root, err := os.OpenRoot(session.Dir)
	if err != nil {
		return "", failure(ErrRevertFailed, err)
	}
	defer func() { obs.LogCleanup(root.Close()) }()
	if err := requireFingerprint(ctx, session.Dir, root, clean, fingerprint, seams); err != nil {
		return "", err
	}
	if err := replaceWithStaged(ctx, session.Dir, root, clean, fingerprint, mode, blob, seams); err != nil {
		return "", err
	}
	if _, err := checkout.Git(ctx, session.Dir, nil, "--literal-pathspecs", "restore", "--source=HEAD", "--staged", "--", clean); err != nil {
		return "", failure(ErrRevertUnstaged, err)
	}
	return clean, nil
}

func requireFingerprint(ctx context.Context, dir string, root *os.Root, clean, fingerprint string, seams revertSeams) error {
	if seams.beforeFingerprint != nil {
		seams.beforeFingerprint(filepath.Join(dir, filepath.FromSlash(clean)))
	}
	current, err := hashRootEntry(ctx, dir, root, clean, clean, nil)
	if err != nil {
		return revertEntryError(dir, clean, err)
	}
	if current != fingerprint {
		return ErrRevertStale
	}
	return nil
}

func replaceWithStaged(ctx context.Context, repo string, root *os.Root, clean, fingerprint, mode, blob string, seams revertSeams) (err error) {
	if seams.beforeFolder != nil {
		seams.beforeFolder(filepath.Join(repo, filepath.FromSlash(clean)))
	}
	dir := path.Dir(clean)
	parent, err := root.OpenRoot(dir)
	if err != nil {
		return revertEntryError(repo, clean, err)
	}
	defer func() { obs.LogCleanup(parent.Close()) }()
	folder, err := root.Stat(dir)
	if err != nil {
		return revertEntryError(repo, clean, err)
	}
	staged := newRevertTemp(root, parent, repo, clean, folder, seams)
	defer func() {
		if discardErr := staged.discard(); discardErr != nil {
			err = errors.Join(err, discardErr)
		}
	}()
	if seams.beforeFill != nil {
		seams.beforeFill(staged.file)
	}
	if err := staged.fill(ctx, repo, clean, mode, blob); err != nil {
		return failure(ErrRevertFailed, err)
	}
	if seams.afterStage != nil {
		seams.afterStage(staged.file)
	}
	if err := staged.requireTarget(ctx, fingerprint); err != nil {
		return err
	}
	if seams.beforeRename != nil {
		seams.beforeRename(staged.file)
	}
	return staged.place(ctx, fingerprint)
}

func revertEntryError(dir, clean string, err error) error {
	if errors.Is(err, ErrRevertStale) || errors.Is(err, fs.ErrNotExist) {
		return ErrRevertStale
	}
	if linkErr := refuseLinkedPath(dir, clean); errors.Is(linkErr, ErrRevertSymlink) {
		return linkErr
	}
	return failure(ErrRevertFailed, err)
}

func headEntry(ctx context.Context, dir, clean string) (string, string, error) {
	out, err := checkout.Git(ctx, dir, nil, "--literal-pathspecs", "ls-tree", "-z", "HEAD", "--", clean)
	if err != nil || out == "" {
		return "", "", err
	}
	fields := strings.Fields(out)
	if len(fields) < treeFields {
		return "", "", ErrRevertMalformedTree
	}
	return fields[0], fields[2], nil
}

func parseFingerprint(raw string) (string, error) {
	normalized := strings.ToLower(strings.TrimSpace(raw))
	if len(normalized) != fingerprintSHA1 && len(normalized) != fingerprintSHA256 {
		return "", ErrRevertBadHash
	}
	if _, err := hex.DecodeString(normalized); err != nil {
		return "", ErrRevertBadHash
	}
	return normalized, nil
}
