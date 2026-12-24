package worktree

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
)

const claimsDir = ".claims"

const claimsDirMode = 0o750

// ErrClaimed reports that another live process holds the claim on a worktree path.
var ErrClaimed = errors.New("worktree path is claimed by another process")

// Claim reserves one worktree path for the process that took it, until Release. A session being placed holds it from
// before its folder is touched until the session is recorded as holding that folder, and a worktree being deleted holds
// it across its checks and its removal, so the two never act on the same folder. The zero Claim reserves nothing.
type Claim struct {
	file string
}

// Claim takes the claim on a worktree path of this instance's sessions. It is kept as a file next to the session
// folders, so processes sharing a repo see the same claim, and it names the process holding it, so a claim left by a
// process that died is taken over. A path outside a sessions root gets the zero Claim, since nothing there is shared.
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
	file := filepath.Join(dir, claimKey(canonical))
	for range 2 {
		created, err := linkOwnPid(dir, file)
		if err != nil {
			return Claim{}, err
		}
		if created {
			return Claim{file: file}, nil
		}
		if holderAlive(file) {
			return Claim{}, ErrClaimed
		}
		removeLogged(file)
	}
	return Claim{}, ErrClaimed
}

// Release gives the claim back. It is safe on the zero Claim and after a previous Release.
func (c Claim) Release() {
	if c.file != "" {
		removeLogged(c.file)
	}
}

func claimKey(canonical string) string {
	sum := sha256.Sum256([]byte(canonical))
	return hex.EncodeToString(sum[:])
}

func linkOwnPid(dir, file string) (bool, error) {
	tmp, err := os.CreateTemp(dir, ".pending-*")
	if err != nil {
		return false, err
	}
	defer removeLogged(tmp.Name())
	_, writeErr := tmp.WriteString(strconv.Itoa(os.Getpid()))
	if err := errors.Join(writeErr, tmp.Close()); err != nil {
		return false, err
	}
	switch err := os.Link(tmp.Name(), file); {
	case err == nil:
		return true, nil
	case errors.Is(err, fs.ErrExist):
		return false, nil
	default:
		return false, err
	}
}

func holderAlive(file string) bool {
	raw, err := fs.ReadFile(os.DirFS(filepath.Dir(file)), filepath.Base(file))
	if err != nil {
		return false
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(raw)))
	if err != nil || pid <= 0 {
		return false
	}
	err = syscall.Kill(pid, 0)
	return err == nil || errors.Is(err, syscall.EPERM)
}
