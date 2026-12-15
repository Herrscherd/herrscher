//go:build windows

package atomicfile

import (
	"errors"
	"os"
)

func syncDirectory(root *os.Root) error {
	handle, err := root.OpenFile(".", os.O_WRONLY, 0)
	if err != nil {
		return err
	}
	return errors.Join(handle.Sync(), handle.Close())
}
