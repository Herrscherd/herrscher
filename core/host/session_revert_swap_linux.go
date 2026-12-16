package host

import (
	"context"
	"errors"
	"io/fs"
	"os"

	"golang.org/x/sys/unix"
)

func exchangeEntries(root *os.Root, first, second string) error {
	dir, err := root.Open(".")
	if err != nil {
		return err
	}
	defer func() { logCleanup(dir.Close()) }()
	fd := int(dir.Fd())
	return unix.Renameat2(fd, first, fd, second, unix.RENAME_EXCHANGE)
}

func (t *revertTemp) place(ctx context.Context, fingerprint string) error {
	staged, err := hashRootEntry(ctx, t.repo, t.root, t.name, t.clean, nil)
	if err != nil {
		return gitFailure(errSessionRevertFailed, err)
	}
	if err := exchangeEntries(t.root, t.name, t.clean); err != nil {
		return gitFailure(errSessionRevertFailed, err)
	}
	if t.seams.afterSwap != nil {
		t.seams.afterSwap(t.file)
	}
	previous, err := hashRootEntry(ctx, t.repo, t.root, t.name, t.clean, nil)
	switch {
	case err == nil && previous == fingerprint:
		return t.settle(ctx, staged)
	case err == nil, errors.Is(err, fs.ErrNotExist), errors.Is(err, errSessionRevertStale):
		return t.restore(ctx, staged, errSessionRevertStale)
	default:
		return t.restore(ctx, staged, gitFailure(errSessionRevertFailed, err))
	}
}

func (t *revertTemp) settle(ctx context.Context, staged string) error {
	if t.seams.beforeSettle != nil {
		t.seams.beforeSettle(t.file)
	}
	current, err := hashRootEntry(ctx, t.repo, t.root, t.clean, t.clean, nil)
	if err != nil {
		return t.keep(errSessionRevertLateWrite, err)
	}
	if current != staged {
		return t.keep(errSessionRevertLateWrite, nil)
	}
	return nil
}

func (t *revertTemp) restore(ctx context.Context, staged string, cause error) error {
	if t.seams.beforeRestore != nil {
		t.seams.beforeRestore(t.file)
	}
	if err := exchangeEntries(t.root, t.name, t.clean); err != nil {
		return t.keep(errSessionRevertRestoreFailed, err)
	}
	current, err := hashRootEntry(ctx, t.repo, t.root, t.name, t.clean, nil)
	if err != nil {
		return t.keep(errSessionRevertKept, err)
	}
	if current != staged {
		return t.keep(errSessionRevertKept, nil)
	}
	return cause
}
