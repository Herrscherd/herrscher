//go:build !linux

package host

import "context"

type swapSeams struct{}

func (t *revertTemp) place(_ context.Context, _ string) error {
	if err := t.root.Rename(t.name, t.clean); err != nil {
		return gitFailure(errSessionRevertFailed, err)
	}
	t.placed = true
	return nil
}
