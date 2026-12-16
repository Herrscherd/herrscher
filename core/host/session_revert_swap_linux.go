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

func (t *revertTemp) place(ctx context.Context, repo, clean, fingerprint string) error {
	staged, err := hashRegularEntry(ctx, repo, clean, t.root, t.name, nil)
	if err != nil {
		return gitFailure(errSessionRevertFailed, err)
	}
	if err := exchangeEntries(t.root, t.name, t.base); err != nil {
		return gitFailure(errSessionRevertFailed, err)
	}
	if t.seams.afterSwap != nil {
		t.seams.afterSwap(t.file())
	}
	previous, err := hashRegularEntry(ctx, repo, clean, t.root, t.name, nil)
	switch {
	case err == nil && previous == fingerprint:
		return t.settle(ctx, repo, clean, staged)
	case err == nil, errors.Is(err, fs.ErrNotExist), errors.Is(err, errSessionRevertStale):
		return t.restore(ctx, repo, clean, staged, errSessionRevertStale)
	default:
		return t.restore(ctx, repo, clean, staged, gitFailure(errSessionRevertFailed, err))
	}
}

func (t *revertTemp) settle(ctx context.Context, repo, clean, staged string) error {
	if t.seams.beforeSettle != nil {
		t.seams.beforeSettle(t.file())
	}
	current, err := hashRegularEntry(ctx, repo, clean, t.root, t.base, nil)
	if err != nil {
		return t.keep(errSessionRevertLateWrite, clean, err)
	}
	if current != staged {
		return t.keep(errSessionRevertLateWrite, clean, nil)
	}
	return nil
}

func (t *revertTemp) restore(ctx context.Context, repo, clean, staged string, cause error) error {
	if t.seams.beforeRestore != nil {
		t.seams.beforeRestore(t.file())
	}
	if err := exchangeEntries(t.root, t.name, t.base); err != nil {
		return t.keep(errSessionRevertRestoreFailed, clean, err)
	}
	current, err := hashRegularEntry(ctx, repo, clean, t.root, t.name, nil)
	if err != nil {
		return t.keep(errSessionRevertKept, clean, err)
	}
	if current != staged {
		return t.keep(errSessionRevertKept, clean, nil)
	}
	return cause
}
