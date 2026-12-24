package worktree

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"sync"

	"github.com/Herrscherd/herrscher/core/localized"
	"github.com/Herrscherd/herrscher/internal/filelock"
)

const claimsDir = ".claims"

const claimsDirMode = 0o750

// ErrClaimed reports that another process holds the claim on a worktree path.
var ErrClaimed = localized.CauseError("worktree path is claimed by another process")

// Claim reserves one worktree path until Release. A session being placed holds it from before its folder is touched
// until the session is recorded as holding that folder, and a worktree being deleted holds it across its checks and its
// removal, so the two never act on the same folder. The reservation is an exclusive kernel lock on a file, released when
// the process holding it exits, even after a crash. The zero Claim reserves nothing.
type Claim struct {
	release func()
}

// Claim takes the claim on a worktree path of this instance's sessions. The claim is a lock file next to the session
// folders, so processes sharing a repo contend on the same lock. A path outside a sessions root gets the zero Claim,
// since nothing there is shared.
func (w *Worktreer) Claim(path string) (Claim, error) {
	return claimPath(path)
}

func claimPath(path string) (Claim, error) {
	canonical, err := canonicalPathForComparison(path)
	if err != nil {
		return Claim{}, err
	}
	if filepath.Base(filepath.Dir(filepath.Dir(canonical))) != sessionsDir {
		return Claim{}, nil
	}
	dir := filepath.Join(filepath.Dir(filepath.Dir(canonical)), claimsDir)
	if err := os.MkdirAll(dir, claimsDirMode); err != nil {
		return Claim{}, err
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return Claim{}, err
	}
	release, reserved, err := filelock.TryAcquireAndRemoveIn(root, claimKey(canonical))
	if err != nil {
		return Claim{}, errors.Join(err, root.Close())
	}
	if !reserved {
		return Claim{}, errors.Join(ErrClaimed, root.Close())
	}
	return Claim{release: sync.OnceFunc(func() {
		release()
		if closeErr := root.Close(); closeErr != nil {
			slog.Warn("close the worktree claim root", "err", closeErr)
		}
	})}, nil
}

// Release gives the claim back. It is safe on the zero Claim and after a previous Release.
func (c Claim) Release() {
	if c.release != nil {
		c.release()
	}
}

func claimKey(canonical string) string {
	sum := sha256.Sum256([]byte(canonical))
	return hex.EncodeToString(sum[:])
}
