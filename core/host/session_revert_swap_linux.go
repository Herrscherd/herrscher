package host

import (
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
