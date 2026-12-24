package host

import (
	"context"
	"errors"
	"io/fs"
	"os"

	"golang.org/x/sys/unix"

	"github.com/Herrscherd/herrscher/core/internal/obs"
)

type revertSeams struct {
	swapSeams

	beforeFingerprint func(file string)
	beforeFolder      func(file string)
	afterStage        func(file string)
	beforeFill        func(file string)
	beforeRename      func(file string)
	beforeRootHash    func(file string)
	beforeRootOpen    func(file string)
}

type swapSeams struct {
	afterSwap      func(file string)
	beforeSettle   func(file string)
	beforeExchange func(file string)
	beforeRestore  func(file string)
}

func exchangeEntries(root, parent *os.Root, first, second string) error {
	rootDir, err := root.Open(".")
	if err != nil {
		return err
	}
	defer func() { obs.LogCleanup(rootDir.Close()) }()
	parentDir, err := parent.Open(".")
	if err != nil {
		return err
	}
	defer func() { obs.LogCleanup(parentDir.Close()) }()
	return unix.Renameat2(int(rootDir.Fd()), first, int(parentDir.Fd()), second, unix.RENAME_EXCHANGE)
}

func (t *revertTemp) requireHeldFolder() error {
	current, err := t.parent.Stat(".")
	if err != nil {
		return gitFailure(errSessionRevertFailed, err)
	}
	if !os.SameFile(t.folder, current) {
		return errSessionRevertStale
	}
	return t.requireSameFolder()
}

func (t *revertTemp) place(ctx context.Context, fingerprint string) error {
	staged, err := hashRootEntry(ctx, t.repo, t.root, t.name, t.clean, nil)
	if err != nil {
		return gitFailure(errSessionRevertFailed, err)
	}
	if heldErr := t.requireHeldFolder(); heldErr != nil {
		return heldErr
	}
	if t.seams.beforeExchange != nil {
		t.seams.beforeExchange(t.file)
	}
	if swapErr := exchangeEntries(t.root, t.parent, t.name, t.base); swapErr != nil {
		return gitFailure(errSessionRevertFailed, swapErr)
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
	if err := t.requireSameFolder(); err != nil {
		return t.keep(errSessionRevertLateWrite, err)
	}
	current, err := hashRootEntry(ctx, t.repo, t.parent, t.base, t.clean, nil)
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
	if err := exchangeEntries(t.root, t.parent, t.name, t.base); err != nil {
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
