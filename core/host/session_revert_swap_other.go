//go:build !linux

package host

import "context"

func (t *revertTemp) place(_ context.Context, _, _, _ string) error {
	if err := t.root.Rename(t.name, t.base); err != nil {
		return gitFailure(errSessionRevertFailed, err)
	}
	t.placed = true
	return nil
}
