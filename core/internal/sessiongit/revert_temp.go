package sessiongit

import (
	"context"
	"crypto/rand"
	"errors"
	"io/fs"
	"os"
	"path"
	"path/filepath"
)

const (
	revertTempPrefix = ".herrscher-revert-"
	revertFilePerm   = 0o666
	revertExecPerm   = 0o777
)

type revertTemp struct {
	root    *os.Root
	parent  *os.Root
	repo    string
	clean   string
	file    string
	dir     string
	base    string
	folder  os.FileInfo
	name    string
	seams   revertSeams
	created bool
	kept    bool
	placed  bool
}

func newRevertTemp(root, parent *os.Root, repo, clean string, folder os.FileInfo, seams revertSeams) *revertTemp {
	return &revertTemp{
		root:   root,
		parent: parent,
		repo:   repo,
		clean:  clean,
		file:   filepath.Join(repo, filepath.FromSlash(clean)),
		dir:    path.Dir(clean),
		base:   path.Base(clean),
		folder: folder,
		name:   revertTempPrefix + rand.Text(),
		seams:  seams,
	}
}

func (t *revertTemp) fill(ctx context.Context, repo, clean, mode, blob string) error {
	switch mode {
	case modeSymlink:
		return t.linkTo(ctx, repo, blob)
	case modeRegular:
		return t.writeContent(ctx, repo, clean, blob, revertFilePerm)
	case modeExecutable:
		return t.writeContent(ctx, repo, clean, blob, revertExecPerm)
	}
	return ErrRevertUnsupportedMode
}

func (t *revertTemp) linkTo(ctx context.Context, repo, blob string) error {
	target, err := headLinkTarget(ctx, repo, blob)
	if err != nil {
		return err
	}
	if err := t.root.Symlink(target, t.name); err != nil {
		return err
	}
	t.created = true
	return nil
}

func (t *revertTemp) writeContent(ctx context.Context, repo, clean, blob string, perm os.FileMode) error {
	file, err := t.root.OpenFile(t.name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, perm)
	if err != nil {
		return err
	}
	t.created = true
	streamErr := streamHeadBlob(ctx, repo, clean, blob, file)
	syncErr := file.Sync()
	closeErr := file.Close()
	return errors.Join(streamErr, syncErr, closeErr)
}

func (t *revertTemp) requireTarget(ctx context.Context, fingerprint string) error {
	if t.seams.beforeRootHash != nil {
		t.seams.beforeRootHash(t.file)
	}
	if err := t.requireRootFingerprint(ctx, fingerprint); err != nil {
		return err
	}
	return t.requireSameFolder()
}

func (t *revertTemp) requireSameFolder() error {
	current, err := t.root.Stat(t.dir)
	if errors.Is(err, fs.ErrNotExist) {
		return ErrRevertStale
	}
	if err != nil {
		return failure(ErrRevertFailed, err)
	}
	if !os.SameFile(t.folder, current) {
		return ErrRevertStale
	}
	return nil
}

func (t *revertTemp) requireRootFingerprint(ctx context.Context, fingerprint string) error {
	current, err := t.hashTarget(ctx)
	if err != nil {
		return revertEntryError(t.repo, t.clean, err)
	}
	if current != fingerprint {
		return ErrRevertStale
	}
	return nil
}

func (t *revertTemp) hashTarget(ctx context.Context) (string, error) {
	return hashRootEntry(ctx, t.repo, t.parent, t.base, t.clean, func() {
		if t.seams.beforeRootOpen != nil {
			t.seams.beforeRootOpen(t.file)
		}
	})
}

func (t *revertTemp) keep(sentinel, cause error) error {
	t.kept = true
	return &KeptError{Temp: t.name, Reason: sentinel, Cause: cause}
}

func (t *revertTemp) discard() error {
	if !t.created || t.kept || t.placed {
		return nil
	}
	return t.root.Remove(t.name)
}
