//go:build !linux

package host

import "context"

type revertSeams struct {
	beforeFingerprint func(file string)
	beforeFolder      func(file string)
	afterStage        func(file string)
	beforeFill        func(file string)
	beforeRename      func(file string)
	beforeRootHash    func(file string)
	beforeRootOpen    func(file string)
}

func (t *revertTemp) place(_ context.Context, _ string) error {
	if err := t.root.Rename(t.name, t.clean); err != nil {
		return gitFailure(errSessionRevertFailed, err)
	}
	t.placed = true
	return nil
}
